package auth

import(
	"bytes"
	"encoding/hex"
	"testing"
)

//================================================

//каждый токен новый, а хеш подходит именно к тому новому
func TestNewToken(t *testing.T){
	token,hash := NewToken()
	other,_ := NewToken()

	if token == other{t.Fatalf("два токена одинаковые")}
	//26 с 32 это 130 бит рандома
	if len(token) < 26{t.Fatalf("длина токена: %v, хотя не меньше 26",len(token))}
	if !bytes.Equal(hash,HashToken(token)){t.Fatal("хеш не от этого токена")}
}

//сверяю с известным ответов, что бы алгоритм СЛУЧАЙНО не поменялся
func TestHashToken(t *testing.T){
	//sha256
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" // FIPS180
	if got := hex.EncodeToString(HashToken("abc")); got != want{t.Fatalf("хеш: %v, хотя %v",got,want)}
}