//go:build ignore
// +build ignore

package main

import (
	"encoding/json"
	"os"
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
)

type User struct {
	ID                int
	Email             sql.NullString
	BagStoreConnected bool
}

func main() {
	db, _ := sql.Open("mysql", "root:@tcp(127.0.0.1:3306)/emoney")
	rows, err := db.Query("SELECT id, email, bag_store_connected FROM users")
	if err != nil {
		os.WriteFile("users.json", []byte(err.Error()), 0644)
		return
	}
	var users []User
	for rows.Next() {
		var u User
		rows.Scan(&u.ID, &u.Email, &u.BagStoreConnected)
		users = append(users, u)
	}
	b, _ := json.MarshalIndent(users, "", "  ")
	os.WriteFile("users.json", b, 0644)
}
