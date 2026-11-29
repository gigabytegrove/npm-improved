package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"time"
)

const (
	engineSocket = "/var/run/docker.sock"
	imageRepository = "ghcr.io/gigabytegrove/npm-improved"
	deploymentLabel = "io.gigabytegrove.npmi.deployment"
	embeddedLabel = "self-contained-host"
	compatibilityLabel = "single-container-host"
	compatibilityCapability = "io.gigabytegrove.npmi.updater-compatibility"
	replacementLabel = "io.gigabytegrove.npmi.replacement"
	replacementEnv = "NPMI_REPLACEMENT_ID"
	canonicalName = "npm-improved"
	canonicalRoot = "/opt/npm-improved"
	projectMount = "/run/npm-improved/project"
)

type object map[string]any

type dockerEngine struct {
	client *http.Client
	version string
}
type engineError struct { Status int; Message string }
func (e *engineError) Error() string { return fmt.Sprintf("Docker Engine HTTP %d: %s", e.Status,e.Message) }
func hasStatus(err error, status int) bool {
	var e *engineError
	return errors.As(err,&e) && e.Status == status
}
type mountInfo struct {
	Type string
	Source string
	Destination string
	Name string
	RW bool
}
type containerInfo struct {
	ID string `json:"Id"`
	Name string
	Image string
	Config object
	HostConfig object
	Mounts []mountInfo
	State struct {
		Running bool
		Status string
		Health *struct { Status string }
	}
}
type imageInfo struct {
	ID string `json:"Id"`
	Architecture string
	Os string
	Variant string
	RepoDigests []string
	Config object
	RootFS struct { Layers []string }
}

var dockerVersionPattern = regexp.MustCompile("^[0-9]+\\.[0-9]+$")
var imageIDPattern = regexp.MustCompile("^sha256:[a-f0-9]{64}$")
var containerIDPattern = regexp.MustCompile("^[a-f0-9]{64}$")
var releaseTagPattern = regexp.MustCompile("^v[0-9]+\\.[0-9]+\\.[0-9]+(?:-(?:alpha|beta|rc)\\.[0-9]+)?$")

func openEngine(ctx context.Context) (*dockerEngine,error) {
	dialer := net.Dialer{Timeout: 5*time.Second}
	d := &dockerEngine{client: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn,error) {
			return dialer.DialContext(ctx,"unix",engineSocket)
		},
		DisableCompression: true,
		ResponseHeaderTimeout: 60*time.Second,
		IdleConnTimeout: 30*time.Second,
	},CheckRedirect: func(_ *http.Request,_ []*http.Request) error { return errors.New("unexpected Docker redirect") }}}
	var info struct { ApiVersion string; MinAPIVersion string }
	if err := d.json(ctx,"GET","/version",nil,&info); err != nil { return nil,err }
	if !dockerVersionPattern.MatchString(info.ApiVersion) { return nil,errors.New("Docker Engine did not return an API version") }
	d.version = "/v"+info.ApiVersion
	return d,nil
}

func (d *dockerEngine) request(ctx context.Context, method,path,contentType string, input io.Reader) (*http.Response,error) {
	req,err := http.NewRequestWithContext(ctx,method,"http://docker"+d.version+path,input)
	if err != nil { return nil,err }
	if contentType != "" { req.Header.Set("Content-Type",contentType) }
	res,err := d.client.Do(req)
	if err != nil { return nil,err }
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		var result struct { Message string }
		_ = json.NewDecoder(io.LimitReader(res.Body,8192)).Decode(&result)
		if len(result.Message)>400 { result.Message=result.Message[:400] }
		return nil,&engineError{res.StatusCode,result.Message}
	}
	return res,nil
}
func (d *dockerEngine) json(ctx context.Context,method,path string,input any,output any) error {
	var body io.Reader
	kind := ""
	if input != nil {
		data,err := json.Marshal(input); if err != nil { return err }
		body=bytes.NewReader(data); kind="application/json"
	}
	res,err := d.request(ctx,method,path,kind,body); if err != nil { return err }
	defer res.Body.Close()
	if output == nil { _,err=io.Copy(io.Discard,io.LimitReader(res.Body,65536)); return err }
	return json.NewDecoder(io.LimitReader(res.Body,8<<20)).Decode(output)
}
func (d *dockerEngine) container(ctx context.Context,id string) (containerInfo,error) {
	var c containerInfo
	err:=d.json(ctx,"GET","/containers/"+url.PathEscape(id)+"/json",nil,&c)
	return c,err
}
func (d *dockerEngine) image(ctx context.Context,id string) (imageInfo,error) {
	var i imageInfo
	err:=d.json(ctx,"GET","/images/"+url.PathEscape(id)+"/json",nil,&i)
	return i,err
}
func (d *dockerEngine) rename(ctx context.Context,id,name string) error {
	return d.json(ctx,"POST","/containers/"+url.PathEscape(id)+"/rename?name="+url.QueryEscape(name),nil,nil)
}
func (d *dockerEngine) create(ctx context.Context,name string,config object) (string,error) {
	var result struct { Id string; Warnings []string }
	err:=d.json(ctx,"POST","/containers/create?name="+url.QueryEscape(name),config,&result)
	if err!=nil { return "",err }
	if !containerIDPattern.MatchString(result.Id) { return "",errors.New("Docker returned an invalid container identity") }
	if len(result.Warnings)>0 { return "",errors.New("Docker reported warnings creating the replacement; recovery required") }
	return result.Id,nil
}
func (d *dockerEngine) start(ctx context.Context,id string) error {
	err:=d.json(ctx,"POST","/containers/"+url.PathEscape(id)+"/start",nil,nil)
	if hasStatus(err,304) { return nil }
	return err
}
func (d *dockerEngine) stopRemove(ctx context.Context,id string) error {
	if !containerIDPattern.MatchString(id) { return errors.New("invalid cleanup container identity") }
	c,err:=d.container(ctx,id)
	if hasStatus(err,404) { return nil }
	if err!=nil { return err }
	if c.ID!=id { return errors.New("cleanup container identity mismatch") }
	if c.State.Running {
		err=d.json(ctx,"POST","/containers/"+id+"/stop?t=30",nil,nil)
		if err!=nil && !hasStatus(err,304) && !hasStatus(err,404) { return err }
	}
	err=d.json(ctx,"DELETE","/containers/"+id+"?v=false&force=false",nil,nil)
	if hasStatus(err,404) { return nil }
	return err
}
func (d *dockerEngine) restartPolicy(ctx context.Context,id string,policy any) error {
	return d.json(ctx,"POST","/containers/"+url.PathEscape(id)+"/update",object{"RestartPolicy":policy},nil)
}
func (d *dockerEngine) findReplacement(ctx context.Context,tx string) (string,error) {
	filters,_:=json.Marshal(map[string][]string{"label":{replacementLabel+"="+tx}})
	var rows []struct { Id string }
	err:=d.json(ctx,"GET","/containers/json?all=true&filters="+url.QueryEscape(string(filters)),nil,&rows)
	if err!=nil { return "",err }
	if len(rows)==0 { return "",nil }
	if len(rows)!=1 || !containerIDPattern.MatchString(rows[0].Id) { return "",errors.New("replacement identity is ambiguous") }
	return rows[0].Id,nil
}
func (d *dockerEngine) stream(ctx context.Context,path,kind string,body io.Reader,progress func(string,int64,int64)) error {
	res,err:=d.request(ctx,"POST",path,kind,body); if err!=nil { return err }
	defer res.Body.Close()
	decoder:=json.NewDecoder(res.Body)
	for {
		var item struct {
			ID string
			Status string
			Error string
			ErrorDetail struct { Message string }
			ProgressDetail struct { Current int64; Total int64 }
		}
		err=decoder.Decode(&item)
		if errors.Is(err,io.EOF) { return nil }
		if err!=nil { return err }
		if item.Error!="" || item.ErrorDetail.Message!="" { return errors.New("Docker image transfer failed: "+strings.TrimSpace(item.Error+" "+item.ErrorDetail.Message)) }
		if progress!=nil && item.ID!="" { progress(item.ID,item.ProgressDetail.Current,item.ProgressDetail.Total) }
	}
}
func (d *dockerEngine) pull(ctx context.Context,tag string,progress func(string,int64,int64)) error {
	if !releaseTagPattern.MatchString(tag) || tag=="v1.8.1" { return errors.New("invalid or withdrawn NPMi release") }
	return d.stream(ctx,"/images/create?fromImage="+url.QueryEscape(imageRepository)+"&tag="+url.QueryEscape(tag),"",nil,progress)
}
func (d *dockerEngine) load(ctx context.Context,archive io.Reader) error {
	return d.stream(ctx,"/images/load?quiet=1","application/x-tar",archive,nil)
}
func (d *dockerEngine) exec(ctx context.Context,id string,argv []string) error {
	var result struct { Id string }
	if err:=d.json(ctx,"POST","/containers/"+id+"/exec",object{"AttachStdout":true,"AttachStderr":true,"Tty":false,"Cmd":argv},&result);err!=nil{return err}
	if !containerIDPattern.MatchString(result.Id) { return errors.New("invalid Docker exec identity") }
	body:=strings.NewReader("{\"Detach\":false,\"Tty\":false}")
	res,err:=d.request(ctx,"POST","/exec/"+result.Id+"/start","application/json",body)
	if err!=nil{return err}
	_,err=io.Copy(io.Discard,res.Body);res.Body.Close()
	if err!=nil{return err}
	var state struct { Running bool; ExitCode int }
	if err=d.json(ctx,"GET","/exec/"+result.Id+"/json",nil,&state);err!=nil{return err}
	if state.Running || state.ExitCode!=0 {return fmt.Errorf("verification command failed (%d)",state.ExitCode)}
	return nil
}
func stringValue(v any) string { s,_:=v.(string);return s }
func asObject(v any) object {
	switch x:=v.(type) {case object:return x;case map[string]any:return object(x);default:return object{}}
}
func label(config object,key string) string { return stringValue(asObject(config["Labels"])[key]) }
func envMap(v any) map[string]string {
	m:=map[string]string{}
	switch list:=v.(type) {
	case []any:
		for _,v:=range list { k,val,ok:=strings.Cut(stringValue(v),"=");if ok {m[k]=val} }
	case []string:
		for _,v:=range list { k,val,ok:=strings.Cut(v,"=");if ok {m[k]=val} }
	}
	return m
}
func envList(m map[string]string) []string {
	list:=make([]string,0,len(m))
	for k,v:=range m {list=append(list,k+"="+v)}
	return list
}

// Only explicitly dual-mode images may use the historical label in the
// embedded updater. Older native-only images cannot start a replacement gate.
func supportsEmbedded(config object) bool {
	return label(config,deploymentLabel)==embeddedLabel ||
		(label(config,deploymentLabel)==compatibilityLabel && label(config,compatibilityCapability)=="dual")
}

func validateDeployment(c containerInfo) error {
	if !containerIDPattern.MatchString(c.ID) || !imageIDPattern.MatchString(c.Image) {
		return errors.New("invalid running application identity")
	}
	if !supportsEmbedded(c.Config) || stringValue(c.HostConfig["NetworkMode"])!="host" ||
		stringValue(c.HostConfig["PidMode"])=="host" || c.HostConfig["AutoRemove"]==true ||
		len(asObject(c.HostConfig["PortBindings"]))!=0 {
		return errors.New("running application does not match the self-contained host-network deployment")
	}
	want:=map[string]string{"/data":canonicalRoot+"/data","/etc/letsencrypt":canonicalRoot+"/letsencrypt",projectMount:canonicalRoot,engineSocket:engineSocket}
	for _,m:=range c.Mounts {
		if source,ok:=want[m.Destination];ok {
			if m.Type!="bind" || m.Source!=source || !m.RW {return fmt.Errorf("unexpected persistent mount %s",m.Destination)}
			delete(want,m.Destination)
		}
		// Anonymous volumes cannot be recreated from image defaults without
		// changing data. Do not accept a deployment that could silently do so.
		if m.Type=="volume" {return errors.New("application named/anonymous volumes require an explicit transition to preserved bind mounts")}
	}
	if len(want)!=0 {return errors.New("required application bind mounts are missing")}
	return nil
}

// Use incoming image defaults unless the operator explicitly changed a value
// in the outgoing container. Never copy old build metadata or an old image
// entrypoint over the incoming image's startup gate.
func replacementConfig(old containerInfo, oldImage,newImage imageInfo,tx string) (object,error) {
	if err:=validateDeployment(old);err!=nil{return nil,err}
	if !imageIDPattern.MatchString(newImage.ID) || !supportsEmbedded(newImage.Config) ||
		newImage.Os!="linux" || len(newImage.RootFS.Layers)==0 || len(newImage.RootFS.Layers)>100 {
		return nil,errors.New("target is not a qualified self-contained application image")
	}
	config:=object{}
	for key,value:=range old.Config {
		switch key {case "Image","Env","Labels","Hostname","Entrypoint","Cmd","Healthcheck":continue}
		if !reflect.DeepEqual(value,oldImage.Config[key]) {config[key]=value}
	}
	for _,key:=range []string{"Entrypoint","Cmd"} {
		if !reflect.DeepEqual(old.Config[key],oldImage.Config[key]) {return nil,fmt.Errorf("custom %s would bypass replacement startup",key)}
	}
	if h:=stringValue(old.Config["Hostname"]);h!="" && h!=old.ID[:12] && h!=old.ID {config["Hostname"]=h}
	if !reflect.DeepEqual(old.Config["Healthcheck"],oldImage.Config["Healthcheck"]) {config["Healthcheck"]=old.Config["Healthcheck"]}
	before:=envMap(oldImage.Config["Env"])
	after:=envMap(newImage.Config["Env"])
	for k,v:=range envMap(old.Config["Env"]) {
		if k=="NPM_BUILD_VERSION" || k=="NPM_BUILD_COMMIT" || k=="NPM_BUILD_DATE" || (k==replacementEnv || k=="NPMI_LEGACY_TRANSITION_ID") {continue}
		if orig,exists:=before[k];!exists || orig!=v {after[k]=v}
	}
	after[replacementEnv]=tx
	config["Env"]=envList(after)
	labels:=object{}
	for k,v:=range asObject(old.Config["Labels"]) {
		if k==replacementLabel || strings.HasPrefix(k,"org.opencontainers.image.") || strings.HasPrefix(k,"io.gigabytegrove.npmi.") {continue}
		if !reflect.DeepEqual(v,asObject(oldImage.Config["Labels"])[k]) {labels[k]=v}
	}
	for k,v:=range asObject(newImage.Config["Labels"]) {if _,exists:=labels[k];!exists {labels[k]=v}}
	labels[replacementLabel]=tx
	if _,exists:=labels["com.docker.compose.image"];exists {labels["com.docker.compose.image"]=newImage.ID}
	config["Labels"]=labels
	config["Image"]=newImage.ID
	host:=object{}
	for k,v:=range old.HostConfig {if k!="ContainerIDFile" {host[k]=v}}
	host["RestartPolicy"]=object{"Name":"no","MaximumRetryCount":0}
	host["AutoRemove"]=false
	config["HostConfig"]=host
	return config,nil
}
