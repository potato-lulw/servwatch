package setup

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"
)

type prompt struct {
	input *bufio.Reader
}

// ask returns the suggestion when the user just presses Enter.
func (questions prompt) ask(question, suggestion string) (string, error) {
	if suggestion == "" {
		fmt.Printf("%s: ", question)
	} else {
		fmt.Printf("%s [%s]: ", question, suggestion)
	}

	line, err := questions.input.ReadString('\n')
	if err != nil {
		if err == io.EOF {
			return "", fmt.Errorf("setup was stopped, nothing was changed")
		}
		return "", err
	}

	answer := strings.TrimSpace(line)
	if answer == "" {
		return suggestion, nil
	}
	return answer, nil
}

func (questions prompt) askNumber(question string, suggestion int) (int, error) {
	for {
		answer, err := questions.ask(question, strconv.Itoa(suggestion))
		if err != nil {
			return 0, err
		}

		number, err := strconv.Atoi(answer)
		if err == nil && number >= 0 {
			return number, nil
		}
		fmt.Println("  Please type a number.")
	}
}

func (questions prompt) askYesOrNo(question string, suggestion bool) (bool, error) {
	suggestedAnswer := "no"
	if suggestion {
		suggestedAnswer = "yes"
	}

	for {
		answer, err := questions.ask(question, suggestedAnswer)
		if err != nil {
			return false, err
		}

		switch strings.ToLower(answer) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Println("  Please type yes or no.")
	}
}

// askSecret does not show what is typed.
func (questions prompt) askSecret(question string) (string, error) {
	keyboard := int(os.Stdin.Fd())
	if !term.IsTerminal(keyboard) {
		return questions.ask(question, "")
	}

	fmt.Printf("%s: ", question)
	secret, err := term.ReadPassword(keyboard)
	fmt.Println()
	return strings.TrimSpace(string(secret)), err
}
