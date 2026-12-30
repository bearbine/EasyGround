package rules

import(
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bearbine/EasyGround/src/backend/internal/panel/servers"	
)

//====================================================

//нет файла = создал
//есть = прочитал
//сломали = отказ
func TestLoad(t *testing.T){
	path := filepath.Join(t.TempDir(),"easyground","rules.json")
	first,err := Load(path)
	if err != nil{t.Fatalf("первый запуск: %v",err)}
	again,err := Load(path)
	if err != nil || again.Memory != first.Memory || again.Image != first.Image{t.Fatalf("прочитал не то что записал: %+v %v",again,err)}
	text,err := os.ReadFile(path)
	if err != nil{t.Fatal(err)}
	good := string(text)

	for name,broken := range map[string]string{
		"лишнее поле":strings.Replace(good,`"memory"`,`"memori": 5,"memory"`,1),
		"не json":good[1:],
		"образ без версии":strings.Replace(good,"{java}","21",1),
		"пустой":"{}",
	}{
		if err := os.WriteFile(path,[]byte(broken),0o600); err != nil{t.Fatal(err)}
		if _,err := Load(path); !errors.Is(err,ErrBroken){t.Errorf("%s: %v, хотя ErrBroken",name,err)}
	}
}

//панель просит лишнее
func TestAllow(t *testing.T){
	r := Rules{Memory:8,Cores:4,Java:[]int{21}}
	for name,tt := range map[string]struct{spec servers.Spec;ok bool}{
		"норм":{servers.Spec{Java:21,Memory:8,Cores:4},true},
		"память":{servers.Spec{Java:21,Memory:9,Cores:4},false},
		"ядра":{servers.Spec{Java:21,Memory:8,Cores:5},false},
		"java":{servers.Spec{Java:17,Memory:8,Cores:4},false},
	}{
		if err := r.Allow(tt.spec); (err == nil) != tt.ok || !tt.ok && !errors.Is(err,ErrForbidden){t.Errorf("%s: %v",name,err)}
	}
}