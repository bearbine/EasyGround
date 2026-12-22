package auth
// nosec не трогайте это важно!! CI без комента падает
import(
	"bufio"
	"context"
	"crypto/sha1" // #nosec G505
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)
//спрашивает hibp, о пароле в учетках
//baseURL поле а не конст
type BreachChecker struct{
	client *http.Client
	baseURL string
}
//ждем ответ не больше 5сек, без зависа если нет нета
func NewBreachChecker() *BreachChecker{return &BreachChecker{client:&http.Client{Timeout:5*time.Second},baseURL:"https://api.pwnedpasswords.com"}}
//========================
//подготовка к сирчу в хибпе
//отдает только префикс
func breachRange(password string)(prefix,suffix string){
	sum := sha1.Sum([]byte(password))// #nosec G401
	hash := strings.ToUpper(hex.EncodeToString(sum[:]))
	return hash[:5],hash[5:]
}

//true = пароль утек; ошибка = не проверил, ЭТО НЕ ЧИСТЫЙ И НЕ УТЕКШИЙ
func (c *BreachChecker) IsBreached(ctx context.Context, password string)(bool,error){
	prefix,suffix := breachRange(password)
	req,err := http.NewRequestWithContext(ctx,http.MethodGet,c.baseURL+"/range/"+prefix,nil)
	if err != nil{return false,fmt.Errorf("запрос: %w",err)}
	
	req.Header.Set("Add-Padding","true")//просьба о строки что бы по размеру ответа не угадали что искали

	resp,err := c.client.Do(req)
	if err != nil{return false,fmt.Errorf("запрос: %w", err)}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK{return false,fmt.Errorf("ответ: %s",resp.Status)}

	//каждая строка ответа это остаток сколько раз утек
	//читаю не больше 1миб 
	//я не убуд ему доверять на все 100 каким бы он не был
	lines := bufio.NewScanner(io.LimitReader(resp.Body,1<<20))
	for lines.Scan(){
		hash,count,ok := strings.Cut(lines.Text(),":")
		if ok && hash == suffix{return count != "0",nil}
	}
	if err := lines.Err(); err != nil {return false,fmt.Errorf("чтение ответа: %w",err)}
	
	return false,nil
}