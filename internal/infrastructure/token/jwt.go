package token

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Issuer 实现 application.TokenIssuer（HS256）。
type Issuer struct {
	secret []byte
}

func NewIssuer(secret string) *Issuer { return &Issuer{secret: []byte(secret)} }

// Issue 用 claims 与过期时间签发 token。
func (i *Issuer) Issue(claims map[string]any, expireAt time.Time) (string, error) {
	c := jwt.MapClaims{}
	for k, v := range claims {
		c[k] = v
	}
	c["iat"] = time.Now().Unix()
	c["exp"] = expireAt.Unix()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(i.secret)
}

// Parse 校验并返回 claims。
func (i *Issuer) Parse(tokenStr string) (jwt.MapClaims, error) {
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return i.secret, nil
	})
	if err != nil || !token.Valid {
		return nil, errors.New("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return claims, nil
}
