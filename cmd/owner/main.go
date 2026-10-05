// Owner creation consumes credentials only on stdin, never in process arguments.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"global-browser/internal/accounts"
	"global-browser/internal/config"
	"io"
	"os"
	"time"
)

func main() {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	data, err := io.ReadAll(io.LimitReader(os.Stdin, 4097))
	if err != nil || len(data) > 4096 {
		fmt.Fprintln(os.Stderr, "Owner setup expects bounded JSON on stdin. Use scripts/create-owner.sh.")
		os.Exit(1)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
		fmt.Fprintln(os.Stderr, "Owner setup expects bounded JSON on stdin. Use scripts/create-owner.sh.")
		os.Exit(1)
	}
	store, err := accounts.Open(config.AccountDataDir(), 12*time.Hour)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Unable to open private account storage.")
		os.Exit(1)
	}
	defer store.Close()
	user, err := store.CreateOwner(input.Email, input.Password)
	input.Password = ""
	if err != nil {
		fmt.Fprintln(os.Stderr, "Owner setup failed:", err)
		os.Exit(1)
	}
	fmt.Println("Owner account saved:", user.Email, "—", user.Role)
}
