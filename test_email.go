package main

import (
	"crypto/tls"
	"fmt"
	"gopkg.in/gomail.v2"
)

func TestSend() {
	m := gomail.NewMessage()
	m.SetAddressHeader("From", "frendya86@gmail.com", "E-Money App")
	m.SetHeader("To", "frendya86@gmail.com")
	m.SetHeader("Subject", "Test Email from Backend")
	m.SetBody("text/html", "<b>Hello!</b> This is a test email to verify SMTP.")

	d := gomail.NewDialer("smtp.gmail.com", 587, "frendya86@gmail.com", "yjkdyrxfftsbbuhh")
	d.TLSConfig = &tls.Config{ServerName: "smtp.gmail.com"}

	err := d.DialAndSend(m)
	if err != nil {
		fmt.Println("Error:", err)
	} else {
		fmt.Println("Email terkirim dengan sukses!")
	}
}
