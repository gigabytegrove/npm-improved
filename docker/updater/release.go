package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// GOARM is a build-time choice, not necessarily the kernel architecture.
// The build injects TARGETVARIANT so ARMv6 and ARMv7 never share an asset.
var targetVariant string
var gitCommitPattern = regexp.MustCompile("^[a-f0-9]{40}$")

const releaseAPI = "https://api.github.com/repos/gigabytegrove/npm-improved/releases/tags/"
const releaseDownloads = "https://github.com/gigabytegrove/npm-improved/releases/download/"
const maxArchiveBytes int64 = 2 << 30

type officialRelease struct {
	Tag string `json:"tag_name"`
	Commit string `json:"target_commitish"`
	Draft bool
	Prerelease bool
	Assets []struct { Name string; Size int64; Digest string }
}
func platformAsset() (string,error) {
	switch runtime.GOARCH {
	case "amd64","arm64","386":return runtime.GOARCH,nil
	case "arm":
		switch targetVariant {case "v6":return "armv6",nil;case "v7":return "armv7",nil}
	}
	return "",errors.New("running architecture does not identify a qualified release platform")
}
func releaseClient() *http.Client {
	return &http.Client{Transport:&http.Transport{
		Proxy:http.ProxyFromEnvironment,
		ResponseHeaderTimeout:45*time.Second,
		IdleConnTimeout:30*time.Second,
	},CheckRedirect:func(req *http.Request,via []*http.Request)error{
		host:=req.URL.Hostname()
		if len(via)>5 || req.URL.Scheme!="https" ||
			(host!="github.com" && host!="api.github.com" && host!="release-assets.githubusercontent.com" && host!="objects.githubusercontent.com") {
			return errors.New("untrusted release download redirect")
		}
		return nil
	}}
}
func download(ctx context.Context,client *http.Client,uri string)(*http.Response,error){
	req,err:=http.NewRequestWithContext(ctx,"GET",uri,nil);if err!=nil{return nil,err}
	req.Header.Set("User-Agent","NPM-Improved-Embedded-Updater")
	req.Header.Set("Accept","application/octet-stream")
	if strings.HasPrefix(uri,releaseAPI){req.Header.Set("Accept","application/vnd.github+json")}
	res,err:=client.Do(req);if err!=nil{return nil,err}
	if res.StatusCode!=200{res.Body.Close();return nil,fmt.Errorf("official release download returned HTTP %d",res.StatusCode)}
	return res,nil
}
func getOfficialRelease(ctx context.Context,tag string)(officialRelease,error){
	var r officialRelease
	if !releaseTagPattern.MatchString(tag) || tag=="v1.8.1"{return r,errors.New("invalid or withdrawn release")}
	res,err:=download(ctx,releaseClient(),releaseAPI+url.PathEscape(tag));if err!=nil{return r,err}
	defer res.Body.Close()
	if err=json.NewDecoder(io.LimitReader(res.Body,2<<20)).Decode(&r);err!=nil{return r,err}
	if r.Tag!=tag || r.Draft || r.Prerelease!=strings.Contains(tag,"-") || !gitCommitPattern.MatchString(r.Commit){
		return r,errors.New("release metadata does not identify the exact published source revision")
	}
	arch,err:=platformAsset();if err!=nil{return r,err}
	asset:="npm-improved-"+tag+"-linux-"+arch+".tar.gz"
	if _,_,err=r.asset(asset);err!=nil{return r,err}
	if _,_,err=r.asset("npm-improved-"+tag+"-SHA256SUMS.txt");err!=nil{return r,err}
	return r,nil
}
func(r officialRelease)asset(name string)(int64,string,error){
	var count int
	var size int64
	var digest string
	for _,a:=range r.Assets{if a.Name==name{count++;size=a.Size;digest=a.Digest}}
	if count!=1 || size<1{return 0,"",fmt.Errorf("release asset unavailable: %s",name)}
	return size,digest,nil
}
func(r officialRelease)verify(i imageInfo)error{
	if !imageIDPattern.MatchString(i.ID) || label(i.Config,deploymentLabel)!=embeddedLabel ||
		strings.TrimPrefix(label(i.Config,"org.opencontainers.image.version"),"v")!=strings.TrimPrefix(r.Tag,"v") ||
		label(i.Config,"org.opencontainers.image.revision")!=r.Commit ||
		i.Os!="linux" || i.Architecture!=runtime.GOARCH || len(i.RootFS.Layers)<1 || len(i.RootFS.Layers)>100{
		return errors.New("downloaded image does not match the published release, platform, or architecture contract")
	}
	if runtime.GOARCH=="arm" && i.Variant!="" && i.Variant!=targetVariant{return errors.New("downloaded ARM image variant does not match this instance")}
	return nil
}
func checksumFor(data []byte,asset string)(string,error){
	var found []string
	for _,line:=range strings.Split(string(data),"\n"){
		fields:=strings.Fields(line)
		if len(fields)!=2 || strings.TrimPrefix(fields[1],"*")!=asset{continue}
		digest:=strings.ToLower(fields[0])
		if !imageIDPattern.MatchString("sha256:"+digest){return "",errors.New("malformed release checksum")}
		found=append(found,digest)
	}
	if len(found)!=1{return "",errors.New("release archive must have exactly one checksum")}
	return found[0],nil
}
func downloadVerifiedArchive(ctx context.Context,d *dockerEngine,r officialRelease,progress func(int64,int64))error{
	arch,err:=platformAsset();if err!=nil{return err}
	asset:="npm-improved-"+r.Tag+"-linux-"+arch+".tar.gz"
	sums:="npm-improved-"+r.Tag+"-SHA256SUMS.txt"
	size,digest,err:=r.asset(asset);if err!=nil{return err}
	if size>maxArchiveBytes{return errors.New("published image archive exceeds the supported size limit")}
	client:=releaseClient()
	base:=releaseDownloads+url.PathEscape(r.Tag)+"/"
	res,err:=download(ctx,client,base+sums);if err!=nil{return err}
	data,err:=io.ReadAll(io.LimitReader(res.Body,65537));res.Body.Close()
	if err!=nil{return err}
	if len(data)>65536{return errors.New("release checksum file is too large")}
	expected,err:=checksumFor(data,asset);if err!=nil{return err}
	if digest!="" && digest!="sha256:"+expected{return errors.New("release asset digest disagrees with checksum file")}
	res,err=download(ctx,client,base+asset);if err!=nil{return err}
	defer res.Body.Close()
	f,err:=os.CreateTemp(projectMount,".npmi-image-");if err!=nil{return err}
	defer os.Remove(f.Name())
	defer f.Close()
	hash:=sha256.New()
	writer:=io.MultiWriter(f,hash)
	buf:=make([]byte,1024*1024)
	var total int64
	last:=time.Time{}
	for{
		n,readErr:=res.Body.Read(buf)
		if n>0{
			total+=int64(n)
			if total>size || total>maxArchiveBytes{return errors.New("release archive exceeds its published size")}
			if _,err=writer.Write(buf[:n]);err!=nil{return err}
			if progress!=nil && time.Since(last)>time.Second{progress(total,size);last=time.Now()}
		}
		if errors.Is(readErr,io.EOF){break}
		if readErr!=nil{return readErr}
	}
	if total!=size || hex.EncodeToString(hash.Sum(nil))!=expected{return errors.New("release archive SHA-256 or size mismatch")}
	if err=f.Sync();err!=nil{return err}
	if _,err=f.Seek(0,io.SeekStart);err!=nil{return err}
	return d.load(ctx,f)
}
