package http

import (
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestHashToken(t *testing.T) {
	// SHA-256("hello") as a fixed vector to prove the hex encoding.
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got := HashToken("hello"); got != want {
		t.Errorf("HashToken(\"hello\") = %q, want %q", got, want)
	}
}

func TestGenerateAPIToken(t *testing.T) {
	token, hash, err := GenerateAPIToken()
	if err != nil {
		t.Fatalf("GenerateAPIToken: %v", err)
	}
	if !strings.HasPrefix(token, "degu_") {
		t.Errorf("token = %q, want prefix %q", token, "degu_")
	}
	if got, want := len(token), len("degu_")+64; got != want {
		t.Errorf("token length = %d, want %d", got, want)
	}
	if hash != HashToken(token) {
		t.Errorf("hash = %q, want HashToken(token) = %q", hash, HashToken(token))
	}

	other, _, err := GenerateAPIToken()
	if err != nil {
		t.Fatalf("GenerateAPIToken: %v", err)
	}
	if other == token {
		t.Error("two generated tokens are identical")
	}
}

func TestSignJWT(t *testing.T) {
	secret := []byte("test-secret")
	signed, err := SignJWT(secret, 42, true)
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}

	parsed, err := jwt.ParseWithClaims(signed, jwt.MapClaims{}, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			t.Fatalf("signing method = %v, want HS256", token.Method)
		}
		return secret, nil
	})
	if err != nil {
		t.Fatalf("parse signed token: %v", err)
	}
	if !parsed.Valid {
		t.Fatal("signed token is not valid")
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatalf("claims type = %T, want jwt.MapClaims", parsed.Claims)
	}

	uid, ok := claims["uid"].(float64)
	if !ok {
		t.Fatalf("uid claim type = %T, want number", claims["uid"])
	}
	if int64(uid) != 42 {
		t.Errorf("uid = %d, want 42", int64(uid))
	}

	adm, ok := claims["adm"].(bool)
	if !ok {
		t.Fatalf("adm claim type = %T, want bool", claims["adm"])
	}
	if !adm {
		t.Error("adm = false, want true")
	}

	expValue, ok := claims["exp"].(float64)
	if !ok {
		t.Fatalf("exp claim type = %T, want number", claims["exp"])
	}
	exp := time.Unix(int64(expValue), 0)
	if want := time.Now().Add(JwtTTL); exp.Sub(want) > time.Minute || want.Sub(exp) > time.Minute {
		t.Errorf("exp = %s, want about %s", exp, want)
	}
	if _, ok := claims["iat"]; !ok {
		t.Error("iat claim is missing")
	}

	if _, err := jwt.ParseWithClaims(signed, jwt.MapClaims{}, func(*jwt.Token) (any, error) {
		return []byte("wrong-secret"), nil
	}); err == nil {
		t.Error("token parsed with the wrong secret")
	}
}

func TestSetAuthCookie(t *testing.T) {
	w := httptest.NewRecorder()
	SetAuthCookie(w, "signed-token")

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != AuthCookie {
		t.Errorf("Name = %q, want %q", c.Name, AuthCookie)
	}
	if c.Value != "signed-token" {
		t.Errorf("Value = %q, want %q", c.Value, "signed-token")
	}
	if c.Path != "/" {
		t.Errorf("Path = %q, want %q", c.Path, "/")
	}
	if !c.HttpOnly {
		t.Error("HttpOnly = false, want true")
	}
	if c.SameSite != nethttp.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", c.SameSite)
	}
	if got, want := c.MaxAge, int(JwtTTL.Seconds()); got != want {
		t.Errorf("MaxAge = %d, want %d", got, want)
	}
}

func TestClearAuthCookie(t *testing.T) {
	w := httptest.NewRecorder()
	ClearAuthCookie(w)

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != AuthCookie {
		t.Errorf("Name = %q, want %q", c.Name, AuthCookie)
	}
	if c.Value != "" {
		t.Errorf("Value = %q, want empty", c.Value)
	}
	if c.MaxAge != -1 {
		t.Errorf("MaxAge = %d, want -1", c.MaxAge)
	}
	if c.Expires.Unix() != 0 {
		t.Errorf("Expires = %s, want Unix epoch", c.Expires)
	}
}
