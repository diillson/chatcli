package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/diillson/chatcli/i18n"
	"github.com/diillson/chatcli/models"
	"github.com/diillson/chatcli/utils"
	"go.uber.org/zap"
)

func (cli *ChatCLI) processSpecialCommands(ctx context.Context, userInput string) (string, string, []models.ImageContent, []models.DocumentContent) {
	var additionalContext string

	// Pre-process @path/to/file mentions into @file path/to/file
	// Matches @./relative/path, @src/file.go, @~/home/file, @/absolute/path
	// but NOT @file (already handled), @command, @coder, @websearch, @webfetch
	userInput = expandPathMentions(userInput)
	typed := userInput

	// Processar comandos especiais
	userInput, context := cli.processHistoryCommand(userInput)
	additionalContext += context

	userInput, context = cli.processGitCommand(userInput)
	additionalContext += context

	userInput, context = cli.processEnvCommand(userInput)
	additionalContext += context

	userInput, context, images, docs := cli.processFileCommand(ctx, userInput)
	additionalContext += context

	// Everything assembled above (git/env/file context) is content the
	// model receives without the user retyping it — same redaction
	// chokepoint as agent tool outputs.
	additionalContext = redactSecretsForLLM(additionalContext)

	// '>' é o operador que separa um comando de contexto da pergunta sobre
	// ele ("@git > resuma"). Só vale quando a entrada usou um desses comandos:
	// em texto comum um '>' é conteúdo (código, comparação, HTML), e cortar a
	// mensagem nele apagava o caractere e deslocava o resto do texto.
	usedContextCommand := userInput != typed || additionalContext != "" || len(images) > 0 || len(docs) > 0
	userInput, additionalContext = applyContextOperator(userInput, additionalContext, usedContextCommand)

	// Remover espaços extras
	userInput = strings.TrimSpace(userInput)

	return userInput, additionalContext, images, docs
}

// applyContextOperator moves what follows the context operator into the
// additional context. The operator is a '>' that starts a word: at the
// beginning of the text or after whitespace. A '>' glued to what precedes it
// ("=>", "->", "</div>", "a>b") is never the operator.
func applyContextOperator(userInput, additionalContext string, usedContextCommand bool) (string, string) {
	if !usedContextCommand {
		return userInput, additionalContext
	}
	idx := contextOperatorIndex(userInput)
	if idx < 0 {
		return userInput, additionalContext
	}
	return userInput[:idx], additionalContext + userInput[idx+1:] + "\n"
}

// contextOperatorIndex returns the byte offset of the first '>' that starts
// a word, or -1.
func contextOperatorIndex(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != '>' {
			continue
		}
		if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' || s[i-1] == '\n' || s[i-1] == '\r' {
			return i
		}
	}
	return -1
}

func removeCommandAndNormalizeSpaces(userInput, command string) string {
	regexPattern := fmt.Sprintf(`(?i)\s*%s\s*`, regexp.QuoteMeta(command))
	re := regexp.MustCompile(regexPattern)
	userInput = re.ReplaceAllString(userInput, " ")
	userInput = regexp.MustCompile(`\s+`).ReplaceAllString(userInput, " ")
	userInput = strings.TrimSpace(userInput)
	return userInput
}

// processHistoryCommand adiciona o histórico do shell ao contexto
func (cli *ChatCLI) processHistoryCommand(userInput string) (string, string) {
	var additionalContext string
	if strings.Contains(strings.ToLower(userInput), "@history") {
		historyData, err := utils.GetShellHistory()
		if err != nil {
			cli.logger.Error("Erro ao obter o histórico do shell", zap.Error(err))
		} else {
			allLines := filterEmptyLines(strings.Split(historyData, "\n"))
			total := len(allLines)

			n := 30
			var lastLines []string
			if total > n {
				lastLines = allLines[total-n:]
			} else {
				lastLines = allLines
			}

			startNumber := total - len(lastLines) + 1
			formatted := make([]string, len(lastLines))
			for i, cmd := range lastLines {
				formatted[i] = fmt.Sprintf("%d: %s", startNumber+i, cmd)
			}
			limitedHistoryData := strings.Join(formatted, "\n")
			additionalContext += "\n" + i18n.T("command.context.shell_history") + ":\n" + limitedHistoryData
		}
		userInput = removeCommandAndNormalizeSpaces(userInput, "@history")
	}
	return userInput, additionalContext
}

// processGitCommand adiciona informações do Git ao contexto
func (cli *ChatCLI) processGitCommand(userInput string) (string, string) {
	var additionalContext string
	if strings.Contains(strings.ToLower(userInput), "@git") {
		executor := utils.NewOSCommandExecutor()
		gitData, err := utils.GetGitInfo(executor)
		if err != nil {
			cli.logger.Error("Erro ao obter informações do Git", zap.Error(err))
		} else {
			additionalContext += "\n" + i18n.T("command.context.git_info") + ":\n" + gitData
		}
		userInput = removeCommandAndNormalizeSpaces(userInput, "@git")
	}
	return userInput, additionalContext
}

// processEnvCommand adiciona as variáveis de ambiente ao contexto
func (cli *ChatCLI) processEnvCommand(userInput string) (string, string) {
	var additionalContext string
	if strings.Contains(strings.ToLower(userInput), "@env") {
		envData := utils.GetEnvVariablesSanitized()
		additionalContext += "\n" + i18n.T("command.context.env_vars") + ":\n" + envData
		userInput = removeCommandAndNormalizeSpaces(userInput, "@env")
	}
	return userInput, additionalContext
}

// directCommand is an "@command" line split into what the shell runs and
// what is meant for the model.
type directCommand struct {
	shell       string // the command line handed to the shell, untouched
	question    string // text after the context operator, for the model
	interactive bool   // -i / --interactive
	sendToAI    bool   // --ai, or a question was given
}

// directCommandLine returns what follows "@command" when the input is an
// "@command" line. Only a line that starts with it is one: text that merely
// mentions "@command" is a normal message, and used to be handed to the
// shell whole.
func directCommandLine(input string) (string, bool) {
	const name = "@command"
	trimmed := strings.TrimSpace(input)
	if len(trimmed) <= len(name) || !strings.EqualFold(trimmed[:len(name)], name) {
		return "", false
	}
	rest := trimmed[len(name):]
	if rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// parseDirectCommand reads the leading flags of an "@command" line and
// separates the shell command from the question about its output.
//
// Flags are only flags before the command: "ls -ai" keeps its own "-ai".
// The question starts at the context operator, a '>' with whitespace on both
// sides and outside quotes. Every other '>' belongs to the shell: "2>&1",
// ">out.txt", ">>log", "awk '$1 > 5'". A question asks for an answer, so it
// sends the output to the model even without --ai.
func parseDirectCommand(raw string) directCommand {
	var parsed directCommand
	rest := strings.TrimSpace(raw)
	for {
		flag, after, _ := strings.Cut(rest, " ")
		switch flag {
		case "-i", "--interactive":
			parsed.interactive = true
		case "--ai", "-ai":
			parsed.sendToAI = true
		default:
			flag = ""
		}
		if flag == "" {
			break
		}
		rest = strings.TrimSpace(after)
	}

	if idx := commandQuestionIndex(rest); idx >= 0 {
		parsed.question = strings.TrimSpace(rest[idx+1:])
		rest = rest[:idx]
		if parsed.question != "" {
			parsed.sendToAI = true
		}
	}
	parsed.shell = strings.TrimSpace(rest)
	return parsed
}

// commandQuestionIndex returns the byte offset of the context operator in a
// shell command line, or -1: the first '>' outside quotes that has
// whitespace (or the start of the line) before it and whitespace (or the
// end of the line) after it.
func commandQuestionIndex(s string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			i++ // the next byte is escaped, in or out of double quotes
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '>':
			before := i == 0 || isBlank(s[i-1])
			after := i+1 == len(s) || isBlank(s[i+1])
			if before && after {
				return i
			}
		}
	}
	return -1
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// directCommandScript is the line the user's shell runs for an "@command":
// its rc file is loaded first, so aliases and functions resolve as they do
// in the user's own terminal.
func directCommandScript(shellConfigPath, command string) string {
	return fmt.Sprintf("source %s && %s", utils.ShellQuote(shellConfigPath), command)
}

// directCommandHistoryMessage is how an "@command" run is kept in the
// conversation, so later questions see the command and what it printed.
// Both arguments must already be sanitized.
func directCommandHistoryMessage(safeCmd, safeOutput string) models.Message {
	return models.Message{
		Role:    "system",
		Content: "Comando: " + safeCmd + "\nSaída:\n" + safeOutput,
	}
}

func (cli *ChatCLI) executeDirectCommand(command string) {
	fmt.Println(i18n.T("command.executing"), command)

	parsed := parseDirectCommand(command)
	command = parsed.shell
	isInteractive := parsed.interactive
	sendToAI := parsed.sendToAI
	aiContext := parsed.question
	if command == "" {
		fmt.Println(i18n.T("command.error.execution"), i18n.T("command.error.empty"))
		return
	}

	// Obter o shell do usuário
	userShell := utils.GetUserShell()
	shellPath, err := exec.LookPath(userShell)
	if err != nil {
		cli.logger.Error("Erro ao localizar o shell", zap.Error(err))
		fmt.Println(i18n.T("command.error.shell_not_found"), err)
		return
	}

	// Obter o caminho do arquivo de configuração do shell
	shellConfigPath := utils.GetShellConfigFilePath(userShell)
	if shellConfigPath == "" {
		fmt.Println(i18n.T("command.error.shell_config_not_found"), userShell)
		return
	}

	// Construir o comando para carregar o arquivo de configuração e executar o comando do usuário
	shellCommand := directCommandScript(shellConfigPath, command)

	cmd := exec.Command(shellPath, "-c", shellCommand) //#nosec G204 -- agent/CLI tool execution; commands validated by command_validator + policy_manager upstream

	if isInteractive {
		fmt.Println(i18n.T("command.warning.interactive"))
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err = cmd.Run()
		if err != nil {
			fmt.Println(i18n.T("command.error.execution"), err)
		}
		// Informar que a saída não foi capturada
		fmt.Println(i18n.T("command.output.not_captured"))
		// Armazenar apenas o comando no histórico
		cli.history = append(cli.history, models.Message{
			Role:    "system",
			Content: fmt.Sprintf("Comando executado: %s", command),
		})
		cli.lastCommandOutput = ""
	} else {
		// Capturar a saída do comando
		outputRaw, err := cmd.CombinedOutput()
		safeOutput := utils.SanitizeSensitiveText(string(outputRaw))
		safeCmd := utils.SanitizeSensitiveText(command)

		// Exibir a saída
		fmt.Println(i18n.T("command.output.header")+":\n\n", safeOutput)

		if err != nil {
			fmt.Println(i18n.T("command.error.execution"), err)
		}

		// Armazenar a saída no histórico
		cli.history = append(cli.history, directCommandHistoryMessage(safeCmd, safeOutput))
		cli.lastCommandOutput = safeOutput

		// se a flag --ai foi passada enviar o output para a IA
		if sendToAI {
			cli.sendOutputToAI(cli.lastCommandOutput, aiContext)
		}
	}

	// Adicionar o comando ao histórico do liner para persistir em .chatcli_history
	//cli.line.AppendHistory(fmt.Sprintf("@command %s", command))
}

// sendOutputToAI envia o output do comando para a IA com o contexto adicional
func (cli *ChatCLI) sendOutputToAI(output string, aiContext string) {
	fmt.Println(i18n.T("command.sending_to_ai"))

	safeOutput := utils.SanitizeSensitiveText(output)
	safeContext := utils.SanitizeSensitiveText(aiContext)
	outputPrompt := i18n.T("command.output.to_ai_prompt", safeOutput, safeContext)

	// Adicionar o output do comando ao histórico como mensagem do usuário
	cli.history = append(cli.history, models.Message{
		Role:    "user",
		Content: outputPrompt,
	})
	// Exibir mensagem "Pensando..." com animação
	cli.animation.ShowThinkingAnimation(cli.Client.GetModelName())

	//Criar um contexto com timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	//Enviar o output e o contexto para a IA
	aiResponse, err := cli.Client.SendPrompt(ctx, outputPrompt, cli.history, cli.UserMaxTokens)

	//parar a animação
	cli.animation.StopThinkingAnimation()

	if err != nil {
		cli.logger.Error("Erro do LLM", zap.Error(err))
		fmt.Println(i18n.T("command.error.processing_request"))
		return
	}

	// Adicionar a resposta da IA ao histórico
	cli.history = append(cli.history, models.Message{
		Role:    "assistant",
		Content: aiResponse,
	})

	// Renderizar a resposta da IA
	renderResponse := cli.renderMarkdown(aiResponse)

	// Exibir a resposta da IA com efeito de digitação
	cli.typewriterEffect(fmt.Sprintf("\n%s:\n%s\n", cli.Client.GetModelName(), renderResponse), 2*time.Millisecond)
}
