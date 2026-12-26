package servers

import(
	"errors"
	"testing"
)

//====================================================

//норм настройки проходят, кривые не
func TestSpecValidate(t *testing.T){
	good := Spec{Jar:"paper-1.21.11.jar",Java:21,Memory:4,Cores:2}
	if err := good.Validate(); err != nil{t.Fatalf("норм настройки: %v",err)}

	tests := []struct{
		name string
		spec Spec
	}{
		//пытается вылезти из своей папки
		{"parent",Spec{"../../evil.jar",21,4,2}},
		{"absolute",Spec{"/etc/evil.jar",21,4,2}},
		//подсовывает джаве настройку вместо файла
		{"option",Spec{"-javaagent.jar",21,4,2}},
		//вторая строка после имени
		{"newline",Spec{"paper.jar\n",21,4,2}},
		{"not_jar",Spec{"start.sh",21,4,2}},
		//такой джавы у нас нету
		{"java",Spec{"paper.jar",11,4,2}},
		{"memory",Spec{"paper.jar",21,3,2}},
		{"cores",Spec{"paper.jar",21,4,1}},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			if err := tt.spec.Validate(); !errors.Is(err,ErrInvalidSpec){t.Fatalf("ошибка: %v, хотя ErrInvalidSpec",err)}
		})
	}
}