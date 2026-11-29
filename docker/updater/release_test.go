package main
import("strings";"testing")
func TestArchiveChecksumIsExactAndUnique(t *testing.T){
	sum:=strings.Repeat("a",64)
	name:="npm-improved-v1.8.3-linux-amd64.tar.gz"
	valid:=sum+"  "+name+"\n"
	if got,err:=checksumFor([]byte(valid),name);err!=nil||got!=sum{t.Fatal(got,err)}
	for _,input:=range []string{valid+valid,"bad  "+name+"\n",sum+"  "+name+".other\n"}{
		if _,err:=checksumFor([]byte(input),name);err==nil{t.Fatal("invalid checksum accepted")}
	}
}
