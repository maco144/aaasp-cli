package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/maco144/aaasp-cli/internal/api"
	"github.com/maco144/aaasp-cli/internal/config"
	"github.com/maco144/aaasp-cli/internal/output"
	"golang.org/x/term"
)

func cmdRegister(args []string) {
	cfg, err := config.Load()
	if err != nil {
		output.Fatal("failed to load config: %v", err)
	}

	reader := bufio.NewReader(os.Stdin)

	fmt.Print("Email: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)

	fmt.Print("Password: ")
	pwBytes, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println()
	if err != nil {
		output.Fatal("failed to read password: %v", err)
	}
	password := string(pwBytes)

	client := api.New(cfg.BaseURL, "")
	result, err := client.Register(email, password)
	if err != nil {
		output.Fatal("%v", err)
	}

	apiKey, _ := result["api_key"].(string)
	if apiKey == "" {
		output.Fatal("registration succeeded but no API key returned")
	}

	finishRegister(os.Stdout, apiKey)
}

// finishRegister saves the new key to the config file and prints it once.
// A base URL set only by AAASP_BASE_URL is not saved. If it differs from the
// file's, the key belongs to another server, so the file is left as it was.
func finishRegister(w io.Writer, apiKey string) {
	fileCfg, err := config.LoadFile()
	envURL := os.Getenv("AAASP_BASE_URL")
	otherServer := err == nil && envURL != "" && envURL != fileCfg.BaseURL
	if err == nil && !otherServer {
		fileCfg.APIKey = apiKey
		err = config.Save(fileCfg)
	}

	fmt.Fprintf(w, "\nRegistered successfully!\n\n")
	fmt.Fprintf(w, "  API key: %s\n\n", apiKey)
	switch {
	case err != nil:
		output.Error("could not save config: %v", err)
		fmt.Fprintf(w, "Keep this key: it was not saved.\n")
	case otherServer:
		fmt.Fprintf(w, "Keep this key: it was not saved, because AAASP_BASE_URL differs from\n")
		fmt.Fprintf(w, "the base URL in ~/.aaasp/config.json. Use it with that AAASP_BASE_URL.\n")
	default:
		fmt.Fprintf(w, "Your key has been saved to ~/.aaasp/config.json\n")
	}
	fmt.Fprintf(w, "You can also set it via: export AAASP_API_KEY=<the key above>\n")
	if err == nil && !otherServer && os.Getenv("AAASP_API_KEY") != "" {
		fmt.Fprintf(w, "AAASP_API_KEY is set and takes priority over the saved key.\n")
	}
}
