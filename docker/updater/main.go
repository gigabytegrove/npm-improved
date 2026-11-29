package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	journalPath = projectMount+"/.npmi-update-journal.json"
	lockPath = projectMount+"/.npmi-update.lock"
	snapshotPath = projectMount+"/.npmi-update-recovery"
	lastPath = projectMount+"/.npmi-update-last.json"
	requestPath = "/data/embedded-update-request.json"
	statusPath = "/data/update-status.json"
	readyPath = "/run/npm-improved/embedded-updater-ready.json"
	activationPath = "/run/npm-improved/activation-ready"
)
var txPattern=regexp.MustCompile("^[a-f0-9]{32}$")
var imageLine=regexp.MustCompile("^[[:space:]]*(?:export[[:space:]]+)?NPM_IMAGE[[:space:]]*=")
var services=[]string{"backend","control-plane","nginx","firewall"}

type updateRequest struct {
	Project string `json:"project_dir"`
	Action string
	TargetImage string `json:"target_image"`
	SourceVersion string `json:"source_version"`
	TargetVersion string `json:"target_version"`
	InitiatedBy string `json:"initiated_by"`
	Reinstall bool
	DatabaseEngine string `json:"database_engine"`
}
type runtimeOps struct {
	d *dockerEngine
	self containerInfo
	boot bool
}
func timestamp() string {return time.Now().UTC().Format(time.RFC3339)}
func readJSONFile(path string,output any,rootOnly bool)error{
	fd,err:=syscall.Open(path,syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK,0)
	if err!=nil{return err}
	f:=os.NewFile(uintptr(fd),path);defer f.Close()
	info,err:=f.Stat();if err!=nil{return err}
	if !info.Mode().IsRegular() || info.Size()>1<<20 || info.Mode().Perm()&0002!=0{return errors.New("unsafe updater state file")}
	if rootOnly && (info.Sys().(*syscall.Stat_t).Uid!=0 || info.Mode().Perm()&0022!=0){return errors.New("updater journal is not root-owned and private")}
	dec:=json.NewDecoder(io.LimitReader(f,1<<20))
	if err=dec.Decode(output);err!=nil{return err}
	var extra any
	if err=dec.Decode(&extra);!errors.Is(err,io.EOF){return errors.New("trailing updater state content")}
	return nil
}
func atomicFile(path string,content []byte,mode os.FileMode,uid,gid int)error{
	dir:=filepath.Dir(path)
	f,err:=os.CreateTemp(dir,".npmi-write-");if err!=nil{return err}
	defer os.Remove(f.Name())
	defer f.Close()
	if err=f.Chmod(mode);err!=nil{return err}
	if err=f.Chown(uid,gid);err!=nil{return err}
	if _,err=f.Write(content);err!=nil{return err}
	if err=f.Sync();err!=nil{return err}
	if err=f.Close();err!=nil{return err}
	if err=os.Rename(f.Name(),path);err!=nil{return err}
	parent,err:=os.Open(dir);if err!=nil{return err};defer parent.Close()
	return parent.Sync()
}
func atomicJSON(path string,value any,mode os.FileMode,uid,gid int)error{
	raw,err:=json.MarshalIndent(value,"","  ");if err!=nil{return err}
	return atomicFile(path,append(raw,'\n'),mode,uid,gid)
}
func dataOwner()(int,int,error){
	s,err:=os.Stat("/data");if err!=nil{return 0,0,err}
	st:=s.Sys().(*syscall.Stat_t)
	return int(st.Uid),int(st.Gid),nil
}
func writeStatus(tx transaction,state,message,detail string)error{
	uid,gid,err:=dataOwner();if err!=nil{return err}
	var v object
	if err=readJSONFile(statusPath,&v,false);err!=nil{v=object{}}
	if v==nil{v=object{}}
	if len(detail)>500{detail=detail[:500]}
	v["state"]=state;v["message"]=message;v["action"]=tx.Action
	if tx.SourceVersion!=""{v["source_version"]=tx.SourceVersion}
	if tx.TargetVersion!=""{v["target_version"]=tx.TargetVersion}
	if tx.StartedAt!=""{v["started_at"]=tx.StartedAt}
	if tx.InitiatedBy!=""{v["initiated_by"]=tx.InitiatedBy}
	v["error"]=nil;v["completed_at"]=nil
	if detail!=""{v["error"]=detail}
	if state=="completed"||state=="rolled_back"||state=="failed"{v["completed_at"]=timestamp()}
	if state=="completed" && tx.Action!="restart"{
		v["previous_image"]=tx.PreviousImage;v["previous_version"]=tx.SourceVersion
		if tx.TargetReference!=""{v["target_image"]=tx.TargetReference}
		if tx.TargetDigest!=""{v["target_digest"]=tx.TargetDigest}
	}
	return atomicJSON(statusPath,v,0600,uid,gid)
}
func logStatus(tx transaction,state,message,detail string){
	if err:=writeStatus(tx,state,message,detail);err!=nil{fmt.Fprintln(os.Stderr,"updater status:",err)}
}
func loadJournal()(*transaction,error){
	var tx transaction
	err:=readJSONFile(journalPath,&tx,true)
	if errors.Is(err,os.ErrNotExist){return nil,nil}
	if err!=nil{return nil,err}
	if !txPattern.MatchString(tx.ID)||!containerIDPattern.MatchString(tx.Outgoing)||
		(tx.Incoming!="" && (!containerIDPattern.MatchString(tx.Incoming)||tx.Incoming==tx.Outgoing))||
		!imageIDPattern.MatchString(tx.PreviousImage){
		return nil,errors.New("invalid replacement journal identity")
	}
	switch tx.Phase{case phasePreparing,phaseQuiescing,phaseSnapshot,phaseCreating,phaseCandidate,phaseRollback,phaseCommitted:default:return nil,errors.New("invalid replacement journal phase")}
	if tx.CandidateMayExist && !tx.SnapshotReady{return nil,errors.New("replacement journal has no recovery snapshot")}
	return &tx,nil
}
func takeLock()(*os.File,error){
	fd,err:=syscall.Open(lockPath,syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0600)
	if err!=nil{return nil,err}
	f:=os.NewFile(uintptr(fd),lockPath)
	st,err:=f.Stat()
	if err!=nil||!st.Mode().IsRegular()||st.Sys().(*syscall.Stat_t).Uid!=0||st.Mode().Perm()&0022!=0{f.Close();return nil,errors.New("unsafe replacement lock")}
	if err=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,err}
	return f,nil
}
func validateProject()error{
	if os.Getenv("NPM_HOST_PROJECT_DIR")!=canonicalRoot{return errors.New("installation must use /opt/npm-improved")}
	for _,pair:=range [][2]string{{"/data",projectMount+"/data"},{"/etc/letsencrypt",projectMount+"/letsencrypt"}}{
		a,err:=os.Lstat(pair[0]);if err!=nil{return err}
		b,err:=os.Lstat(pair[1]);if err!=nil{return err}
		if !a.IsDir()||!b.IsDir()||!os.SameFile(a,b){return errors.New("persistent bind mount differs from the canonical installation")}
	}
	root,err:=os.Lstat(projectMount);if err!=nil{return err}
	if !root.IsDir()||root.Sys().(*syscall.Stat_t).Uid!=0||root.Mode().Perm()&0022!=0{return errors.New("project root must be a private root-owned directory")}
	env,err:=os.Lstat(projectMount+"/.env");if err!=nil{return err}
	if !env.Mode().IsRegular()||env.Mode().Perm()&0022!=0{return errors.New("unsafe project environment file")}
	mounts,err:=os.ReadFile("/proc/self/mountinfo");if err!=nil{return err}
	for _,line:=range strings.Split(string(mounts),"\n"){
		fields:=strings.Fields(line);if len(fields)<5{continue}
		for _,prefix:=range []string{"/data/","/etc/letsencrypt/",projectMount+"/data/",projectMount+"/letsencrypt/"}{
			if strings.HasPrefix(fields[4],prefix){return errors.New("nested persistent mounts must be preserved explicitly before updating")}
		}
	}
	return nil
}
func identify(ctx context.Context,d *dockerEngine,tx *transaction)(containerInfo,error){
	hostname,err:=os.Hostname();if err!=nil{return containerInfo{},err}
	ids:=[]string{canonicalName}
	if tx!=nil{ids=append(ids,tx.Outgoing);if tx.Incoming!=""{ids=append(ids,tx.Incoming)}}
	seen:=map[string]bool{}
	var matches []containerInfo
	for _,id:=range ids{
		c,err:=d.container(ctx,id)
		if hasStatus(err,404){continue}
		if err!=nil{return containerInfo{},err}
		if seen[c.ID]{continue};seen[c.ID]=true
		if stringValue(c.Config["Hostname"])==hostname && envMap(c.Config["Env"])[replacementEnv]==os.Getenv(replacementEnv){matches=append(matches,c)}
	}
	if len(matches)!=1{return containerInfo{},errors.New("cannot uniquely identify this NPMi container")}
	return matches[0],validateDeployment(matches[0])
}
func(o *runtimeOps) Save(tx transaction)error{
	if err:=atomicJSON(journalPath,tx,0600,0,0);err!=nil{return err}
	switch tx.Phase{
	case phasePreparing:logStatus(tx,"preflight","Checking embedded updater and release.", "")
	case phaseQuiescing:logStatus(tx,"staging","Stopping application services for a consistent recovery snapshot.","")
	case phaseSnapshot:logStatus(tx,"staging","Saving persistent database and certificate recovery snapshot.","")
	case phaseCreating:logStatus(tx,"restarting","Creating the incoming NPMi application.","")
	case phaseCandidate:logStatus(tx,"verifying","Starting and verifying the incoming NPMi application.","")
	case phaseRollback:logStatus(tx,"rolling_back","Restoring the previous application.",tx.Failure)
	case phaseCommitted:logStatus(tx,"verifying","Replacement verified; retiring the previous instance.","")
	}
	return nil
}
func(o *runtimeOps) Stage(ctx context.Context,tx *transaction)error{
	if err:=validateProject();err!=nil{return err}
	// Reuse the actual backend database resolution, including runtime overrides.
	if tx.DatabaseEngine!="sqlite" && tx.DatabaseEngine!="mysql" && tx.DatabaseEngine!="postgres"{return errors.New("unsupported database engine")}
	if err:=databaseRecovery(ctx,"inspect",tx.DatabaseEngine);err!=nil{return err}
	if err:=os.Remove(requestPath);err!=nil{return err}
	old,err:=o.d.image(ctx,o.self.Image);if err!=nil{return err}
	tx.PreviousImage=old.ID
	switch tx.Action{
	case "restart":
		tx.TargetImage=old.ID;tx.TargetReference=old.ID
	case "rollback":
		var last transaction
		if err=readJSONFile(lastPath,&last,true);err!=nil{return errors.New("no verified local rollback image is recorded")}
		if last.PreviousImage!=tx.TargetImage || last.SourceVersion!=tx.TargetVersion{return errors.New("rollback does not match the last verified image")}
		tx.TargetReference=tx.TargetImage
	default:
		if tx.TargetImage!=imageRepository+":"+tx.TargetVersion{return errors.New("target is not the exact official NPMi release")}
		r,err:=getOfficialRelease(ctx,tx.TargetVersion);if err!=nil{return err}
		logStatus(*tx,"pulling","Downloading "+tx.TargetVersion+" from the official registry.","")
		lastUpdate:=time.Time{}
		type size struct{ current,total int64 }
		layers:=map[string]size{}
		progress:=func(id string,current,total int64){
			if total>0{layers[id]=size{current,total}}
			if time.Since(lastUpdate)<time.Second{return};lastUpdate=time.Now()
			var c,t int64;for _,v:=range layers{c+=v.current;t+=v.total}
			if t>0{logStatus(*tx,"pulling",fmt.Sprintf("Downloading image layers: %d / %d MiB.",c>>20,t>>20),"")}
		}
		if err=o.d.pull(ctx,tx.TargetVersion,progress);err!=nil{
			logStatus(*tx,"pulling","Registry unavailable; downloading the SHA-256 verified release archive.","")
			if err=downloadVerifiedArchive(ctx,o.d,r,func(current,total int64){
				logStatus(*tx,"pulling",fmt.Sprintf("Downloading release archive: %d / %d MiB.",current>>20,total>>20),"")
			});err!=nil{return err}
		}
		next,err:=o.d.image(ctx,tx.TargetImage);if err!=nil{return err}
		if err=r.verify(next);err!=nil{return err}
		tx.TargetReference=tx.TargetImage;tx.TargetImage=next.ID
		for _,digest:=range next.RepoDigests{if strings.HasPrefix(digest,imageRepository+"@sha256:"){tx.TargetReference=digest;tx.TargetDigest=strings.TrimPrefix(digest,imageRepository+"@");break}}
	}
	next,err:=o.d.image(ctx,tx.TargetImage);if err!=nil{return err}
	if strings.TrimPrefix(label(next.Config,"org.opencontainers.image.version"),"v")!=strings.TrimPrefix(tx.TargetVersion,"v"){return errors.New("local image version differs from the requested target")}
	_,err=replacementConfig(o.self,old,next,tx.ID)
	return err
}
func runCommand(ctx context.Context,name string,args ...string)error{
	cmd:=exec.CommandContext(ctx,name,args...)
	cmd.Stdout=os.Stdout;cmd.Stderr=os.Stderr
	return cmd.Run()
}
func s6Change(ctx context.Context,direction string)error{
	args:=append([]string{direction,"-t","45000","change"},services...)
	return runCommand(ctx,"s6-rc",args...)
}
func assertQuiescent()error{
	entries,err:=os.ReadDir("/proc");if err!=nil{return err}
	for _,entry:=range entries{
		if _,err:=strconv.Atoi(entry.Name());err!=nil{continue}
		raw,err:=os.ReadFile("/proc/"+entry.Name()+"/cmdline");if err!=nil||len(raw)==0{continue}
		cmd:=strings.ToLower(string(raw))
		// Reject service processes and detached certificate jobs that could
		// still write the database or certificates after supervisor shutdown.
		for _,word:=range []string{"nginx:","/usr/sbin/nginx","node\x00","npm-improved-control-plane","npm-firewall-agent","certbot","/opt/certbot/"}{
			if strings.Contains(cmd,word){return errors.New("an application process is still running after service shutdown")}
		}
	}
	return nil
}
func(o *runtimeOps) Quiesce(ctx context.Context,tx transaction)error{
	if err:=s6Change(ctx,"-d");err!=nil{return err}
	if err:=os.Remove(activationPath);err!=nil&&!errors.Is(err,os.ErrNotExist){return err}
	return assertQuiescent()
}
func snapshotOwner(tx transaction)error{
	st,err:=os.Lstat(snapshotPath);if err!=nil{return err}
	if !st.IsDir()||st.Sys().(*syscall.Stat_t).Uid!=0||st.Mode().Perm()&0077!=0{return errors.New("unsafe recovery snapshot directory")}
	raw,err:=os.ReadFile(snapshotPath+"/transaction");if err!=nil{return err}
	if strings.TrimSpace(string(raw))!=tx.ID{return errors.New("recovery snapshot belongs to another transaction")}
	return nil
}
func syncTree(ctx context.Context,source,destination string,restore bool)error{
	args:=[]string{"-aHAX","--numeric-ids","--one-file-system","--delete"}
	// The snapshot destination is new. Only restore needs content checksums.
	if restore{args=append(args,"--checksum")}
	// Access logs are intentionally retained across rollback; never duplicate
	// a potentially large log tree into a recovery snapshot.
	if source=="/data/"||destination=="/data/"{args=append(args,"--exclude=/logs/")}
	return runCommand(ctx,"rsync",append(args,"--",source,destination)...)
}
func databaseRecovery(ctx context.Context,action,engine string)error{
	if err:=runCommand(ctx,"node","/app/lib/update-database.js",action,engine,snapshotPath+"/database.snapshot");err!=nil{return fmt.Errorf("external database %s failed: %w",action,err)}
	return nil
}
func(o *runtimeOps) Snapshot(ctx context.Context,tx transaction)error{
	if err:=assertQuiescent();err!=nil{return err}
	// Create the marker in a private temporary directory and publish it
	// atomically, so an interrupted snapshot is always identifiable.
	stage,err:=os.MkdirTemp(projectMount,".npmi-recovery-stage-");if err!=nil{return err}
	defer os.RemoveAll(stage)
	if err=atomicFile(stage+"/transaction",[]byte(tx.ID+"\n"),0600,0,0);err!=nil{return err}
	if _,err=os.Lstat(snapshotPath);!errors.Is(err,os.ErrNotExist){return errors.New("an unresolved recovery snapshot already exists")}
	if err=os.Rename(stage,snapshotPath);err!=nil{return err}
	for _,name:=range []string{"data","letsencrypt"}{
		if err:=os.Mkdir(snapshotPath+"/"+name,0700);err!=nil{return err}
		src:="/data/";if name=="letsencrypt"{src="/etc/letsencrypt/"}
		if err:=syncTree(ctx,src,snapshotPath+"/"+name+"/",false);err!=nil{return err}
	}
	if tx.DatabaseEngine!="sqlite"&&tx.DatabaseEngine!=""{if err:=databaseRecovery(ctx,"capture",tx.DatabaseEngine);err!=nil{return err}}
	if err:=runCommand(ctx,"cp","--preserve=all","--",projectMount+"/.env",snapshotPath+"/.env");err!=nil{return err}
	return runCommand(ctx,"sync","-f",snapshotPath)
}
func(o *runtimeOps) CreateIncoming(ctx context.Context,tx transaction)(string,error){
	old,err:=o.d.container(ctx,tx.Outgoing);if err!=nil{return "",err}
	if old.Name!="/"+canonicalName{return "",errors.New("outgoing container name changed unexpectedly")}
	before,err:=o.d.image(ctx,tx.PreviousImage);if err!=nil{return "",err}
	after,err:=o.d.image(ctx,tx.TargetImage);if err!=nil{return "",err}
	config,err:=replacementConfig(old,before,after,tx.ID);if err!=nil{return "",err}
	if err=o.d.rename(ctx,old.ID,canonicalName+"-previous-"+tx.ID[:12]);err!=nil{return "",err}
	return o.d.create(ctx,canonicalName,config)
}
func(o *runtimeOps) StartIncoming(ctx context.Context,tx transaction)error{
	c,err:=o.d.container(ctx,tx.Incoming);if err!=nil{return err}
	if c.Name!="/"+canonicalName||c.Image!=tx.TargetImage||label(c.Config,replacementLabel)!=tx.ID{return errors.New("replacement identity changed")}
	if err=validateDeployment(c);err!=nil{return err}
	return o.d.start(ctx,c.ID)
}
func waitHealthy(ctx context.Context,d *dockerEngine,id,version string)error{
	ctx,cancel:=context.WithTimeout(ctx,4*time.Minute);defer cancel()
	for{
		c,err:=d.container(ctx,id)
		if err!=nil{return err}
		if !c.State.Running{return errors.New("application container stopped during startup")}
		if c.State.Health!=nil && c.State.Health.Status=="healthy"{
			if err=d.exec(ctx,id,[]string{"/usr/bin/check-health"});err==nil{
				if err=d.exec(ctx,id,[]string{"nginx","-t"});err!=nil{return err}
				port:=envMap(c.Config["Env"])["NPM_ADMIN_PORT"];if port==""{port="81"}
				n,err:=strconv.Atoi(port);if err!=nil||n<1||n>65535{return errors.New("invalid management port")}
				req,err:=http.NewRequestWithContext(ctx,"GET","http://127.0.0.1:"+port+"/api/",nil);if err!=nil{return err}
				client:=&http.Client{Timeout:5*time.Second,Transport:&http.Transport{Proxy:nil}}
				res,err:=client.Do(req)
				if err==nil{
					var info struct{ Status string;Version struct{Display string} }
					err=json.NewDecoder(io.LimitReader(res.Body,65536)).Decode(&info);res.Body.Close()
					if err==nil&&res.StatusCode==200&&info.Status=="OK"&&strings.TrimPrefix(info.Version.Display,"v")==strings.TrimPrefix(version,"v"){return nil}
				}
			}
		}
		select{case<-ctx.Done():return errors.New("application did not pass health and version verification");case<-time.After(2*time.Second):}
	}
}
func(o *runtimeOps) VerifyIncoming(ctx context.Context,tx transaction)error{
	if err:=waitHealthy(ctx,o.d,tx.Incoming,tx.TargetVersion);err!=nil{return err}
	if _,err:=os.Stat("/data/npmx-update-identity-checkpoint.json");!errors.Is(err,os.ErrNotExist){return errors.New("NPMX identity was not reconciled before startup")}
	return nil
}
func replaceImageEnvironment(path,ref string)error{
	if strings.ContainsAny(ref,"\r\n\t ")||ref==""{return errors.New("unsafe target image reference")}
	s,err:=os.Lstat(path);if err!=nil{return err}
	if !s.Mode().IsRegular()||s.Size()>1<<20{return errors.New("unsafe environment file")}
	raw,err:=os.ReadFile(path);if err!=nil{return err}
	lines:=strings.Split(strings.TrimSuffix(string(raw),"\n"),"\n")
	var out []string
	for _,line:=range lines{if !imageLine.MatchString(line){out=append(out,line)}}
	out=append(out,"NPM_IMAGE="+ref)
	owner:=s.Sys().(*syscall.Stat_t)
	return atomicFile(path,[]byte(strings.Join(out,"\n")+"\n"),s.Mode().Perm(),int(owner.Uid),int(owner.Gid))
}
func(o *runtimeOps) PrepareCommit(ctx context.Context,tx transaction)error{
	old,err:=o.d.container(ctx,tx.Outgoing);if err!=nil{return err}
	if tx.Action!="restart"{if err=replaceImageEnvironment(projectMount+"/.env",tx.TargetReference);err!=nil{return err}}
	policy:=old.HostConfig["RestartPolicy"];if policy==nil{policy=object{"Name":"unless-stopped"}}
	// The incoming instance becomes restartable only after health checks.
	// The startup gate still refuses an uncommitted candidate after a crash.
	return o.d.restartPolicy(ctx,tx.Incoming,policy)
}
func(o *runtimeOps) RemoveIncoming(ctx context.Context,tx transaction)error{
	id,err:=o.d.findReplacement(ctx,tx.ID);if err!=nil{return err}
	if id==""{return nil}
	if id==tx.Outgoing||(tx.Incoming!=""&&id!=tx.Incoming){return errors.New("refusing to remove a container not owned by this replacement")}
	return o.d.stopRemove(ctx,id)
}
func(o *runtimeOps) RestoreSnapshot(ctx context.Context,tx transaction)error{
	if err:=snapshotOwner(tx);err!=nil{return err}
	if err:=assertQuiescent();err!=nil{return err}
	for _,pair:=range [][2]string{{snapshotPath+"/data/","/data/"},{snapshotPath+"/letsencrypt/","/etc/letsencrypt/"}}{
		if err:=syncTree(ctx,pair[0],pair[1],true);err!=nil{return err}
	}
	if err:=runCommand(ctx,"cp","--preserve=all","--",snapshotPath+"/.env",projectMount+"/.env");err!=nil{return err}
	if tx.DatabaseEngine!="sqlite"&&tx.DatabaseEngine!=""{if err:=databaseRecovery(ctx,"restore",tx.DatabaseEngine);err!=nil{return err}}
	return runCommand(ctx,"sync","-f",projectMount)
}
func(o *runtimeOps) ResumeOutgoing(ctx context.Context,tx transaction)error{
	c,err:=o.d.container(ctx,tx.Outgoing);if err!=nil{return err}
	if c.Name!="/"+canonicalName{if err=o.d.rename(ctx,c.ID,canonicalName);err!=nil{return err}}
	if err=markActivated();err!=nil{return err}
	if o.boot{return nil}
	return s6Change(ctx,"-u")
}
func(o *runtimeOps) VerifyOutgoing(ctx context.Context,tx transaction)error{
	if o.boot{return nil}
	return waitHealthy(ctx,o.d,tx.Outgoing,tx.SourceVersion)
}
func cleanSnapshot(tx transaction)error{
	if _,err:=os.Lstat(snapshotPath);errors.Is(err,os.ErrNotExist){return nil}else if err!=nil{return err}
	if err:=snapshotOwner(tx);err!=nil{return err}
	return os.RemoveAll(snapshotPath)
}
func removeIfExists(path string)error{
	err:=os.Remove(path);if errors.Is(err,os.ErrNotExist){return nil};return err
}
func(o *runtimeOps) FinishRollback(ctx context.Context,tx transaction)error{
	if o.boot{
		// Startup recovery ran before S6 or the backend could access data.
		// Retain the journal until the outgoing application is healthy again.
		tx.CandidateMayExist=false;tx.SnapshotReady=false;tx.QuiesceStarted=false
		return o.Save(tx)
	}
	state:="failed";message:="Update failed; the running application was retained."
	if tx.QuiesceStarted||tx.CandidateMayExist||tx.Restored{
		state="rolled_back";message="Previous application restored and verified."
	}
	if err:=writeStatus(tx,state,message,tx.Failure);err!=nil{return err}
	if err:=removeIfExists(requestPath);err!=nil{return err}
	if err:=removeIfExists("/data/npmx-update-identity-checkpoint.json");err!=nil{return err}
	if err:=cleanSnapshot(tx);err!=nil{return err}
	return removeIfExists(journalPath)
}
func(o *runtimeOps) FinishCommitted(ctx context.Context,tx transaction)error{
	if o.self.ID!=tx.Incoming{return errors.New("only the incoming instance can complete replacement")}
	if err:=waitHealthy(ctx,o.d,tx.Incoming,tx.TargetVersion);err!=nil{return err}
	if err:=o.d.stopRemove(ctx,tx.Outgoing);err!=nil{return err}
	if tx.Action!="restart"{if err:=atomicJSON(lastPath,tx,0600,0,0);err!=nil{return err}}
	if err:=cleanSnapshot(tx);err!=nil{return err}
	if err:=removeIfExists(requestPath);err!=nil{return err}
	if err:=markActivated();err!=nil{return err}
	if err:=writeStatus(tx,"completed","NPM Improved replacement completed and verified.","");err!=nil{return err}
	return removeIfExists(journalPath)
}
func markActivated()error{
	if err:=os.MkdirAll(filepath.Dir(activationPath),0755);err!=nil{return err}
	return atomicFile(activationPath,[]byte("active\n"),0644,0,0)
}
func startupGate()error{
	if _,err:=os.Lstat(projectMount);errors.Is(err,os.ErrNotExist){return markActivated()}
	tx,err:=loadJournal();if err!=nil{return err}
	if tx==nil{
		var legacy struct {
			ID string `json:"id"`
			DatabaseEngine string `json:"database_engine"`
			SourceSchema string `json:"source_schema"`
			SourceConnection string `json:"source_connection"`
			Restore bool `json:"restore"`
		}
		err:=readJSONFile(projectMount+"/.npmi-legacy-transition.json",&legacy,true)
		if errors.Is(err,os.ErrNotExist){return markActivated()}
		if err!=nil{return err}
		if !txPattern.MatchString(legacy.ID)||legacy.ID!=os.Getenv("NPMI_LEGACY_TRANSITION_ID"){return errors.New("legacy transition ownership mismatch")}
		if err:=removeIfExists(activationPath);err!=nil{return err}
		// A legacy external DB must be recoverable before any candidate service
		// starts. The host transition may restart this same candidate in
		// recovery-only mode; it never starts a separate database helper.
		if legacy.DatabaseEngine!=""{
			ctx,cancel:=context.WithTimeout(context.Background(),30*time.Minute);defer cancel()
			file:=projectMount+"/.npmi-legacy-database.snapshot"
			if legacy.DatabaseEngine!="mysql"&&legacy.DatabaseEngine!="postgres"{return errors.New("invalid legacy database recovery engine")}
			if legacy.Restore{
				if err:=runCommand(ctx,"node","/app/lib/update-database.js","restore",legacy.DatabaseEngine,file,legacy.SourceSchema,legacy.SourceConnection);err!=nil{return err}
				if err:=atomicFile(projectMount+"/.npmi-legacy-database-restored",[]byte(legacy.ID+"\n"),0600,0,0);err!=nil{return err}
				return errors.New("legacy recovery completed; application startup intentionally held")
			}
			if _,err:=os.Lstat(file);!errors.Is(err,os.ErrNotExist){return errors.New("legacy database recovery snapshot already exists")}
			if err:=runCommand(ctx,"node","/app/lib/update-database.js","capture",legacy.DatabaseEngine,file,legacy.SourceSchema,legacy.SourceConnection);err!=nil{return err}
		}
		return nil
	}
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Minute);defer cancel()
	d,err:=openEngine(ctx);if err!=nil{return err}
	self,err:=identify(ctx,d,tx);if err!=nil{return err}
	if self.ID==tx.Incoming{
		if tx.Phase==phaseCommitted{return markActivated()}
		if tx.Phase!=phaseCandidate||!tx.SnapshotReady{return errors.New("candidate startup is not authorized by the replacement journal")}
		lock,err:=takeLock()
		if err==nil{lock.Close();return errors.New("outgoing recovery authority is not running")}
		if !errors.Is(err,syscall.EWOULDBLOCK){return err}
		// Reject schema-changing external DB updates before any candidate service
		// can run migrations or mutate the shared connection.
		if tx.DatabaseEngine!="sqlite"&&tx.DatabaseEngine!=""{if err:=databaseRecovery(ctx,"verify",tx.DatabaseEngine);err!=nil{return err}}
		// No activation marker until commit. Only the health endpoint may
		// respond while candidate background jobs and write APIs are held.
		return removeIfExists(activationPath)
	}
	if self.ID!=tx.Outgoing||tx.Phase==phaseCommitted{return errors.New("retired application must not reopen persistent state")}
	lock,err:=takeLock();if err!=nil{return err};defer lock.Close()
	tx.Failure="Interrupted replacement recovered during container startup."
	ops:=&runtimeOps{d:d,self:self,boot:true}
	if err:=recoverHandoff(ctx,ops,tx,self.ID);err!=nil{return err}
	return markActivated()
}
func newTransactionFromRequest(c containerInfo,r updateRequest)(transaction,error){
	var tx transaction
	if r.Project!=canonicalRoot||!releaseTagPattern.MatchString(r.SourceVersion)||!releaseTagPattern.MatchString(r.TargetVersion)||
		strings.TrimPrefix(label(c.Config,"org.opencontainers.image.version"),"v")!=strings.TrimPrefix(r.SourceVersion,"v"){
		return tx,errors.New("update request source, target or installation identity is invalid")
	}
	switch r.Action{case "update","restart","rollback":default:return tx,errors.New("unsupported update action")}
	if r.Action=="rollback"&&!imageIDPattern.MatchString(r.TargetImage){return tx,errors.New("rollback requires the verified immutable previous image")}
	if r.Action=="restart"&&r.SourceVersion!=r.TargetVersion{return tx,errors.New("restart version mismatch")}
	token:=make([]byte,16);if _,err:=rand.Read(token);err!=nil{return tx,err}
	action:=r.Action;if r.Reinstall&&action=="update"{action="reinstall"}
	target:=r.TargetImage;if action=="restart"{target=c.Image}
	return transaction{ID:hex.EncodeToString(token),Outgoing:c.ID,PreviousImage:c.Image,TargetImage:target,SourceVersion:r.SourceVersion,TargetVersion:r.TargetVersion,Action:action,DatabaseEngine:r.DatabaseEngine,InitiatedBy:r.InitiatedBy,StartedAt:timestamp()},nil
}
func writeReady(ready bool,reason string){
	_ = os.MkdirAll(filepath.Dir(readyPath),0755)
	_ = atomicJSON(readyPath,object{"mode":"embedded","ready":ready,"checkedAt":timestamp(),"project_dir":canonicalRoot,"reason":reason},0644,0,0)
}
// An orphaned preflight status must not disable updates indefinitely. A
// real transaction has a durable journal or request; allow the backend time
// to publish its authenticated request before clearing an abandoned status.
func clearAbandonedStatus()error{
	var status struct { State string; Action string; StartedAt string `json:"started_at"` }
	if err:=readJSONFile(statusPath,&status,false);errors.Is(err,os.ErrNotExist){return nil}else if err!=nil{return err}
	switch status.State{case "preflight","pulling","staging","restarting","verifying","rolling_back":default:return nil}
	started,err:=time.Parse(time.RFC3339Nano,status.StartedAt)
	if err==nil&&time.Since(started)<2*time.Minute{return nil}
	lock,err:=takeLock();if errors.Is(err,syscall.EWOULDBLOCK){return nil};if err!=nil{return err};defer lock.Close()
	if tx,err:=loadJournal();err!=nil||tx!=nil{return err}
	if _,err:=os.Lstat(requestPath);!errors.Is(err,os.ErrNotExist){return nil}
	// Reread after taking the lock to avoid clearing a newly queued action.
	var current struct { State string; StartedAt string `json:"started_at"` }
	if err:=readJSONFile(statusPath,&current,false);err!=nil{return err}
	if current.State!=status.State||current.StartedAt!=status.StartedAt{return nil}
	return writeStatus(transaction{Action:status.Action},"failed","Abandoned update status cleared; no replacement was pending.","")
}
func tick()error{
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Minute);defer cancel()
	if err:=validateProject();err!=nil{writeReady(false,err.Error());return err}
	d,err:=openEngine(ctx);if err!=nil{writeReady(false,"Docker Engine is unavailable");return err}
	tx,err:=loadJournal();if err!=nil{writeReady(false,"Replacement journal is invalid");return err}
	self,err:=identify(ctx,d,tx);if err!=nil{writeReady(false,err.Error());return err}
	if tx!=nil{
		writeReady(false,"Application replacement is in progress")
		// Incoming is read-only until commit; old is never allowed to
		// finalize or reopen services after a committed replacement.
		if (tx.Phase==phaseCommitted&&self.ID!=tx.Incoming)||(tx.Phase!=phaseCommitted&&self.ID!=tx.Outgoing){return nil}
		lock,err:=takeLock();if errors.Is(err,syscall.EWOULDBLOCK){return nil};if err!=nil{return err};defer lock.Close()
		tx,err=loadJournal();if err!=nil||tx==nil{return err}
		return recoverHandoff(ctx,&runtimeOps{d:d,self:self},tx,self.ID)
	}
	writeReady(true,"")
	var r updateRequest
	if err=readJSONFile(requestPath,&r,false);errors.Is(err,os.ErrNotExist){return clearAbandonedStatus()}else if err!=nil{logStatus(transaction{},"failed","Invalid embedded update request.",err.Error());return removeIfExists(requestPath)}
	lock,err:=takeLock();if errors.Is(err,syscall.EWOULDBLOCK){return nil};if err!=nil{return err};defer lock.Close()
	tx,err=loadJournal();if err!=nil||tx!=nil{return err}
	t,err:=newTransactionFromRequest(self,r)
	if err!=nil{
		logStatus(transaction{Action:r.Action,SourceVersion:r.SourceVersion,TargetVersion:r.TargetVersion},"failed","Invalid update request.",err.Error())
		return removeIfExists(requestPath)
	}
	writeReady(false,"Application replacement is in progress")
	return executeHandoff(ctx,&runtimeOps{d:d,self:self},&t)
}
func main(){
	if len(os.Args)==2&&os.Args[1]=="--startup-gate"{
		if err:=startupGate();err!=nil{fmt.Fprintln(os.Stderr,"embedded updater startup gate:",err);os.Exit(1)}
		return
	}
	for{
		if err:=tick();err!=nil{fmt.Fprintln(os.Stderr,"embedded updater:",err)}
		time.Sleep(2*time.Second)
	}
}
