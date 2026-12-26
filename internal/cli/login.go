package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"sakura/internal/config"
	"sakura/internal/i18n"
	"sakura/internal/oauth"
	"sakura/internal/providercatalog"
	"sakura/internal/providerurl"
	"sakura/internal/redaction"
	"sakura/internal/tui"
)

func defaultValidateEndpointKey(ctx context.Context, baseURL, key string) error {
	client := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return validateKeyAt(ctx, baseURL, key, client)
}

func validateKeyAt(ctx context.Context, baseURL, key string, client *http.Client) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("API key is empty")
	}
	url := strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build validation request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("reach the endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("the endpoint rejected the API key (HTTP %d)", resp.StatusCode)
	}
	return fmt.Errorf("unexpected endpoint response (HTTP %d)", resp.StatusCode)
}

func runLogin(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	parsed, err := parseLoginArgs(args)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if parsed.help {
		if err := writeLoginHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if parsed.apiKeyFromArgv {
		warnAPIKeyArgv(stderr)
	}
	if parsed.oauth != "" {
		return runLoginOAuth(parsed, stdout, stderr, deps)
	}
	var key string
	if parsed.apiKeyStdin {
		key, err = readAPIKeyStdin(deps.stdin, stderr)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	} else {
		key = strings.TrimSpace(parsed.apiKey)
	}
	keyPrompt := helpText(i18n.CLIOutputLoginKeyPromptFor, parsed.name)
	if key == "" {
		key, err = readLoginKeyPrompt(stdout, deps.stdin, keyPrompt)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
	}
	if key == "" {
		return writeExecUsageError(stderr, helpText(i18n.CLIErrorAPIKeyRequired))
	}
	if deps.validateEndpointKey == nil {
		return writeAppError(stderr, "login validator unavailable", exitCrash)
	}
	ctx, stop := signalContext()
	defer stop()
	if validateErr := deps.validateEndpointKey(ctx, parsed.baseURL, key); validateErr != nil {
		msg := redaction.RedactString(validateErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, helpText(i18n.CLIErrorLogin, msg), exitProvider)
	}
	result, saveErr := saveSetupProvider(deps, tui.SetupSelection{
		CatalogID: providercatalog.SakuraID,
		Name:      parsed.name,
		BaseURL:   parsed.baseURL,
		Model:     parsed.model,
		APIKey:    key,
	}, setupSaveOptions{})
	if saveErr != nil {
		msg := redaction.RedactString(saveErr.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return writeAppError(stderr, msg, exitCrash)
	}
	if result.KeyStoreFallback {
		warnKeyStoreFallback(stderr, result.ConfigPath)
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputLoginAPIKeySaved, result.Provider.Name, result.ConfigPath)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runLoginOAuth(parsed loginArgs, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	manager, err := newAuthManager(deps)
	if err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, redaction.Options{}), exitCrash)
	}
	if deps.validateEndpointKey == nil {
		return writeAppError(stderr, "login validator unavailable", exitCrash)
	}
	ctx, stop := signalContext()
	defer stop()
	token, err := manager.Login(ctx, parsed.oauth, oauthLinkOpener(ctx, stdout, stderr, deps, parsed.noBrowser))
	if err != nil {
		msg := redaction.ErrorMessage(err, redaction.Options{})
		return writeAppError(stderr, helpText(i18n.CLIErrorLoginOAuth, msg), exitProvider)
	}
	token.Binding.BaseURL = parsed.baseURL
	secrets := redaction.Options{ExtraSecretValues: []string{token.AccessToken, token.RefreshToken}}
	if validateErr := deps.validateEndpointKey(ctx, parsed.baseURL, token.AccessToken); validateErr != nil {
		msg := redaction.RedactString(validateErr.Error(), secrets)
		return writeAppError(stderr, helpText(i18n.CLIErrorLogin, msg), exitProvider)
	}
	if err := manager.Save(parsed.oauth, token); err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, secrets), exitCrash)
	}
	result, saveErr := saveSetupProvider(deps, tui.SetupSelection{
		CatalogID: providercatalog.SakuraID,
		Name:      parsed.name,
		BaseURL:   parsed.baseURL,
		Model:     parsed.model,
	}, setupSaveOptions{keyless: true})
	if saveErr != nil {
		return writeAppError(stderr, redaction.ErrorMessage(saveErr, secrets), exitCrash)
	}
	if err := dropProfileKey(result.ConfigPath, result.Provider.Name); err != nil {
		return writeAppError(stderr, redaction.ErrorMessage(err, secrets), exitCrash)
	}
	if _, err := fmt.Fprint(stdout, helpText(i18n.CLIOutputLoginOAuthDone, result.Provider.Name, result.ConfigPath)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func dropProfileKey(configPath, name string) error {
	if store, err := config.ProviderKeyStoreAt(filepath.Dir(configPath)); err == nil {
		if _, err := store.Delete(name); err != nil {
			return err
		}
	}
	_, err := config.ClearProviderInlineKey(configPath, name)
	return err
}

func isSakuraGatewayName(name string) bool {
	descriptor, ok := providercatalog.Get(name)
	return ok && descriptor.ID == providercatalog.SakuraID
}

type loginArgs struct {
	apiKey               string
	apiKeyStdin          bool
	apiKeyFromArgv       bool
	baseURL, name, model string
	oauth                string
	noBrowser, help      bool
}

func parseLoginArgs(args []string) (loginArgs, error) {
	var parsed loginArgs
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return loginArgs{help: true}, nil
		case arg == "--api-key-stdin":
			parsed.apiKeyStdin = true
		case arg == "--api-key":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.apiKey = value
			parsed.apiKeyFromArgv = true
			i = next
		case strings.HasPrefix(arg, "--api-key="):
			value, err := requiredInlineFlagValue(arg, "--api-key")
			if err != nil {
				return loginArgs{}, err
			}
			parsed.apiKey = value
			parsed.apiKeyFromArgv = true
		case arg == "--base-url" || arg == "--name" || arg == "--model" || arg == "--oauth":
			value, next, err := nextFlagValue(args, i, arg)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.setEndpointFlag(arg, value)
			i = next
		case strings.HasPrefix(arg, "--base-url=") || strings.HasPrefix(arg, "--name=") || strings.HasPrefix(arg, "--model=") || strings.HasPrefix(arg, "--oauth="):
			flag, _, _ := strings.Cut(arg, "=")
			value, err := requiredInlineFlagValue(arg, flag)
			if err != nil {
				return loginArgs{}, err
			}
			parsed.setEndpointFlag(flag, value)
		case arg == "--no-browser":
			parsed.noBrowser = true
		case strings.HasPrefix(arg, "-"):
			return loginArgs{}, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			return loginArgs{}, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
		}
	}
	if parsed.apiKeyFromArgv && parsed.apiKeyStdin {
		return loginArgs{}, execUsageError{"use either --api-key or --api-key-stdin, not both"}
	}
	if parsed.noBrowser && parsed.oauth == "" {
		return loginArgs{}, execUsageError{"--no-browser requires --oauth"}
	}
	if parsed.oauth != "" {
		switch {
		case parsed.baseURL == "":
			return loginArgs{}, execUsageError{"--oauth requires --base-url"}
		case parsed.name != "":
			return loginArgs{}, execUsageError{"--oauth already names the profile; drop --name"}
		case strings.TrimSpace(parsed.apiKey) != "":
			return loginArgs{}, execUsageError{"--oauth and --api-key are mutually exclusive"}
		case parsed.apiKeyStdin:
			return loginArgs{}, execUsageError{"--oauth and --api-key-stdin are mutually exclusive"}
		}
		parsed.name = parsed.oauth
	}
	if err := parsed.validateEndpoint(); err != nil {
		return loginArgs{}, err
	}
	return parsed, nil
}

func (a *loginArgs) setEndpointFlag(flag, value string) {
	value = strings.TrimSpace(value)
	switch flag {
	case "--base-url":
		a.baseURL = value
	case "--name":
		a.name = value
	case "--model":
		a.model = value
	case "--oauth":
		a.oauth = value
	}
}

func (a loginArgs) validateEndpoint() error {
	label := "--name"
	if a.oauth != "" {
		label = "--oauth"
	}
	if a.baseURL == "" {
		return execUsageError{"--base-url is required: `sakura login` saves a key for your own endpoint; for a known provider run `sakura providers connect <provider>`"}
	}
	if a.name == "" {
		return execUsageError{"--base-url requires --name <profile> (the name of the saved endpoint profile)"}
	}
	if isSakuraGatewayName(a.name) {
		return execUsageError{fmt.Sprintf("%s %q is reserved; pick another profile name", label, a.name)}
	}
	if oauth.ValidateProviderName(a.name) != nil {
		return execUsageError{fmt.Sprintf("invalid %s %q: use letters, digits, '.', '_' or '-' (max 64)", label, a.name)}
	}
	var problem *providerurl.Error
	if errors.As(providerurl.Validate(a.baseURL), &problem) {
		return execUsageError{loginBaseURLMessage(problem.Problem)}
	}
	return nil
}

func loginBaseURLMessage(problem providerurl.Problem) string {
	switch problem {
	case providerurl.Malformed:
		return "invalid --base-url: not a valid URL (expected e.g. https://gateway.example.com/v1)"
	case providerurl.Credentials:
		return "--base-url must not embed credentials (user:password@); use the prompt or --api-key-stdin"
	case providerurl.NoHost:
		return "--base-url needs a host, e.g. https://gateway.example.com/v1"
	case providerurl.Query:
		return "--base-url must not contain a query string or fragment"
	default:
		return "--base-url must use https (http is accepted only for localhost and private-network hosts)"
	}
}

func readLoginKeyPrompt(stdout io.Writer, stdin io.Reader, prompt string) (string, error) {
	if stdin == nil {
		return "", nil
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if _, err := fmt.Fprint(stdout, prompt); err != nil {
			return "", err
		}
		hidden, err := term.ReadPassword(int(file.Fd()))
		_, _ = fmt.Fprintln(stdout)
		if err != nil {
			return "", fmt.Errorf("read API key: %w", err)
		}
		return strings.TrimSpace(string(hidden)), nil
	}
	if _, err := fmt.Fprint(stdout, prompt); err != nil {
		return "", err
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read API key: %w", err)
	}
	return strings.TrimSpace(line), nil
}

func writeLoginHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, helpText(i18n.CLIHelpLogin))
	return err
}
