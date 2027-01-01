package nethttp

import (
	"encoding/json"
	"net/http"
)

// ConsoleConfigPath is where an operator console reads its runtime settings.
const ConsoleConfigPath = "/console-config.json"

// consoleConfig is what a single-page console needs that is not in its bundle.
// The environment is omitted when it is not one the console can name, so the
// app shows no label.
type consoleConfig struct {
	Environment string `json:"environment,omitempty"`
}

// ConsoleConfigHandler answers a console's runtime settings for the deployment
// named by env (for example IDENTITY_ENV or NOTIFIER_ENV). It is read at
// runtime, not baked into the build, so one image tells staging from
// production.
func ConsoleConfigHandler(env string) http.Handler {
	body, err := json.Marshal(consoleConfig{Environment: environmentLabel(env)})
	if err != nil {
		// A struct of one string cannot fail to marshal.
		panic(err)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

			return
		}

		w.Header().Set(headerContentType, "application/json")
		_, _ = w.Write(append(body, '\n'))
	})
}

// environmentLabel names an environment value for the console, or "" for one
// it does not know.
func environmentLabel(env string) string {
	switch env {
	case "prod", "production":
		return "Production"
	case "staging":
		return "Staging"
	case "dev", "development":
		return "Development"
	default:
		return ""
	}
}
