package servers

import(
	"errors"
	"fmt"
	"regexp"
	"slices"
)

//меньше этого ПОКА ЧТО не дам
//тестов не блыо вообще, я просто из балды придумал
//ограничение, потом оно будет обоснованным
const(
	MinMemory = 4
	MinCores = 2
)

//java
var javaVersions = []int{8,17,21,25}

//просто имя файла
var jarName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,99}\.jar$`)

var ErrInvalidSpec = errors.New("некорректные настройки сервера")

//найстройки сервера
type Spec struct{
	Jar string //джарник
	Java int //версия джавы
	Memory int //гб
	Cores int //ядра
}

//====================================================

func (s Spec) Validate() error{
	switch{

	case !jarName.MatchString(s.Jar):
		return fmt.Errorf("%w: нужен файл .jar из папки сервера",ErrInvalidSpec)
	case !slices.Contains(javaVersions,s.Java):
		return fmt.Errorf("%w: java бывает %v",ErrInvalidSpec,javaVersions)
	case s.Memory < MinMemory:
		return fmt.Errorf("%w: памяти от %d гб",ErrInvalidSpec,MinMemory)
	case s.Cores < MinCores:
		return fmt.Errorf("%w: ядер от %d",ErrInvalidSpec,MinCores)
		
	}
	return nil
}

func (s Spec) Text() string{return fmt.Sprintf("%s, java %d, %d гб, ядер %d",s.Jar,s.Java,s.Memory,s.Cores)}