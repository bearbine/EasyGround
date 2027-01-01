package auth

import(
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

//готовый пример 9449
const(
	exampleProof = "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA"
	exampleKeyHash = "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I"
)


//===========================================================

//верная слюна проходит
func TestCheckProof(t *testing.T){
	good := SignedRequest{Method:"GET",URL:"https://resource.example.org/protectedresource",Token:"Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU"}
	signedAt := time.Unix(1562262618,0)

	proof,err := CheckProof(exampleProof,good,signedAt.Add(time.Minute))
	if err != nil{t.Fatalf("пример из стандарта: %v",err)}
	if got := base64.RawURLEncoding.EncodeToString(proof.KeyHash); got != exampleKeyHash{t.Fatalf("слюна: %s, хотя %s",got,exampleKeyHash)}
	if proof.ID != "e1j3V_bKic8-LAEB" || !proof.IssuedAt.Equal(signedAt){t.Fatalf("номер %q,время %v",proof.ID,proof.IssuedAt)}

	tests := []struct{
		name string
		text string
		request SignedRequest
		now time.Time
	}{
		//записку от одного запроса приложили к другому
		{"method",exampleProof,SignedRequest{Method:"DELETE",URL:good.URL,Token:good.Token},signedAt},
		{"url",exampleProof,SignedRequest{Method:good.Method,URL:"https://resource.example.org/other",Token:good.Token},signedAt},
		{"token",exampleProof,SignedRequest{Method:good.Method,URL:good.URL,Token:"other-token"},signedAt},
		//старая и из будущего
		{"old",exampleProof,good,signedAt.Add(61*time.Second)},
		{"future",exampleProof,good,signedAt.Add(-61*time.Second)},
		//поменяли одну букву в подписи
		{"signature",exampleProof[:len(exampleProof)-10]+"A"+exampleProof[len(exampleProof)-9:],good,signedAt},
		//записки нет или это мусор
		{"empty","",good,signedAt},
		{"garbage","a.b.c",good,signedAt},
	}
	for _,tt := range tests{
		t.Run(tt.name,func(t *testing.T){
			if _,err := CheckProof(tt.text,tt.request,tt.now); !errors.Is(err,ErrInvalidProof){t.Fatalf("ошибка: %v, хотя ErrInvalidProof",err)}
		})
	}
}

