package docker

import(
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

//докер
func openDocker(t *testing.T) *client{
	t.Helper()
	uid := os.Getuid()
	for path,owner := range map[string]int{fmt.Sprintf("/run/user/%d/docker.sock",uid):uid,"/var/run/docker.sock":0}{
		c := newClient(path,owner)
		if c.ask(t.Context(),"GET","/version",nil,nil) == nil{return c}
	}
	if os.Getenv("CI") == "true"{t.Fatal("нету докера")}
	t.Skip("нету докера")

	return nil
}

//первый разговор
func TestClient(t *testing.T){
	c := openDocker(t)

	var version struct{Version string}
	if err := c.ask(t.Context(),"GET","/version",nil,&version); err != nil || version.Version == ""{t.Errorf("версия: %q %v",version.Version,err)}
	if err := c.ask(t.Context(),"GET","/containers/easyground-nobody/json",nil,nil); !errors.Is(err,errMissing){t.Errorf("нет такого: %v, хотя errMissing",err)}
	//меньше 6 мб докер не дает
	tiny := map[string]any{"Image":"scratch","HostConfig":map[string]any{"Memory":1}}
	if err := c.ask(t.Context(),"POST","/containers/create",tiny,nil); err == nil || !strings.Contains(err.Error(),"6MB"){t.Errorf("кривые настройки: %v, хотя отказ",err)}
}