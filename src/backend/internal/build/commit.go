package build

import(
	"runtime/debug"
)

//======================================================================

//с какого коммита собрано
func Commit() string{
	info,ok := debug.ReadBuildInfo()
	if !ok {return "?"}

	commit,edits := "?",""
	for _,setting := range info.Settings{
		
		switch{
			case setting.Key == "vcs.revision":
				commit = setting.Value[:min(7,len(setting.Value))]
			case setting.Key == "vcs.modified" && setting.Value == "true":
				edits = "+правки"

		}
	}
	return commit+edits
}