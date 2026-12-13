package main

// hashpass 生成 bcrypt 密码哈希，用于重置 zws_user.password。
// 用法：go run ./cmd/hashpass <明文密码>
import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("用法: go run ./cmd/hashpass <明文密码>")
		os.Exit(1)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(os.Args[1]), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(h))
}
