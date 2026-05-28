package proxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const caCommonName = "Choreo Studio Proxy CA"

// CertStatus reports whether the MITM CA is installed where clients can trust it.
type CertStatus struct {
	SimulatorInstalled bool   `json:"simulatorInstalled"`
	MacTrusted         bool   `json:"macTrusted"`
	MacInstallError    string `json:"macInstallError,omitempty"`
	SimInstallError    string `json:"simInstallError,omitempty"`
}

// InstallSimulatorCA adds the CA to the booted iOS simulator keychain.
func InstallSimulatorCA(certPath string) (installed bool, errMsg string) {
	cmd := exec.Command("xcrun", "simctl", "keychain", "booted", "add-root-cert", certPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if strings.Contains(strings.ToLower(msg), "already") {
			return true, ""
		}
		return false, msg
	}
	return true, ""
}

// TrustMacCA adds the CA to the user's login keychain as a trusted root.
// Required when the Mac system proxy is enabled — simulator and Mac traffic
// validate TLS against macOS trust stores, not only the simulator keychain.
func TrustMacCA(certPath string) (trusted bool, errMsg string) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false, "home directory unavailable"
	}
	keychain := filepath.Join(home, "Library/Keychains/login.keychain-db")
	cmd := exec.Command("security", "add-trusted-cert", "-r", "trustRoot", "-k", keychain, certPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		if strings.Contains(strings.ToLower(msg), "already") ||
			strings.Contains(strings.ToLower(msg), "duplicate") {
			return true, ""
		}
		return false, msg
	}
	return true, ""
}

// CertStatusFor returns current trust state for the given CA cert file.
func CertStatusFor(certPath string) CertStatus {
	st := CertStatus{}
	if certPath == "" {
		return st
	}
	st.SimulatorInstalled = simulatorHasCA()
	st.MacTrusted = macTrustsCA(certPath)
	return st
}

func simulatorHasCA() bool {
	cmd := exec.Command("xcrun", "simctl", "keychain", "booted", "list-certificates")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), caCommonName)
}

func macTrustsCA(certPath string) bool {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	keychain := filepath.Join(home, "Library/Keychains/login.keychain-db")
	cmd := exec.Command("security", "find-certificate", "-c", caCommonName, keychain)
	if err := cmd.Run(); err != nil {
		return false
	}
	verify := exec.Command("security", "verify-cert", "-c", certPath)
	return verify.Run() == nil
}
