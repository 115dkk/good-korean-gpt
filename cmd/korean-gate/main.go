package main

import (
	"encoding/json"
	"io"
	"os"

	"github.com/115dkk/good-korean-gpt/internal/gate"
)

func dispatch(args []string, in io.Reader) (out gate.Output) {
	// 훅에 오류가 나더라도 턴을 멈추지 않는다.
	defer func() {
		if err := recover(); err != nil {
			out = gate.Failure(err)
		}
	}()
	if len(args) > 0 {
		switch args[0] {
		case "session":
			return gate.Run(gate.Session, in)
		case "tool":
			return gate.Run(gate.Tool, in)
		case "reply":
			return gate.Run(gate.Reply, in)
		}
	}
	return nil
}

func main() {
	if out := dispatch(os.Args[1:], os.Stdin); out != nil {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(out)
	}
}
