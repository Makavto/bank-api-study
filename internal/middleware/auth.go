package middleware

import (
	"context"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"strconv"
	"strings"
)

type key string

const UserIDKey key = "userID"

func Auth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				jsonErr(w, "authorization required", 401)
				return
			}
			claims := &jwt.RegisteredClaims{}
			t, e := jwt.ParseWithClaims(strings.TrimPrefix(h, "Bearer "), claims, func(t *jwt.Token) (any, error) { return []byte(secret), nil }, jwt.WithValidMethods([]string{"HS256"}))
			if e != nil || !t.Valid {
				jsonErr(w, "invalid token", 401)
				return
			}
			id, e := strconv.ParseInt(claims.Subject, 10, 64)
			if e != nil {
				jsonErr(w, "invalid token subject", 401)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), UserIDKey, id)))
		})
	}
}
func UserID(r *http.Request) int64 { return r.Context().Value(UserIDKey).(int64) }
func jsonErr(w http.ResponseWriter, s string, c int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(c)
	json.NewEncoder(w).Encode(map[string]string{"error": s})
}
