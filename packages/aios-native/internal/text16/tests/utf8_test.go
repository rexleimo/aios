package text16_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"math/rand"
	"os/exec"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestPlainUTF8DecodeMatchesNodeIncludingMalformedSequences(t *testing.T) {
	inputs := [][]byte{
		{}, {0xef, 0xbb, 0xbf, 'x'}, {0xed, 0xa0, 0x80}, {0xed, 0xb0, 0x80},
		{0xe2, 0x82}, {0xf0, 0x9f, 0x98}, {0xc0, 0x80}, {0xf4, 0x90, 0x80, 0x80},
		[]byte("valid 😀 中文\x00 text"),
	}
	random := rand.New(rand.NewSource(20261127))
	for i := 0; i < 2048; i++ {
		value := make([]byte, random.Intn(48))
		_, _ = random.Read(value)
		inputs = append(inputs, value)
	}
	encoded := make([]string, len(inputs))
	for i, input := range inputs {
		encoded[i] = base64.StdEncoding.EncodeToString(input)
	}
	request, err := json.Marshal(encoded)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "-e", `let raw='';process.stdin.setEncoding('utf8');process.stdin.on('data',x=>raw+=x);process.stdin.on('end',()=>console.log(JSON.stringify(JSON.parse(raw).map(x=>Buffer.from(x,'base64').toString('utf8')))));`)
	command.Stdin = bytes.NewReader(request)
	response, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	var expected []string
	if err := json.Unmarshal(response, &expected); err != nil {
		t.Fatal(err)
	}
	for i, input := range inputs {
		if actual := text16.DecodeUTF8(input); actual != expected[i] {
			t.Fatalf("input %x: got %q, Node %q", input, actual, expected[i])
		}
	}
}
