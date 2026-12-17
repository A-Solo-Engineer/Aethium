package sandbox

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SecurityPolicy defines the sandbox access control boundaries.
type SecurityPolicy struct {
	AllowFilesystem   bool
	AllowedReadRoots  []string
	AllowedWriteRoots []string
	AllowEnv          bool
	AllowedEnvVars    []string
	AllowNetwork      bool
	AllowedHosts      []string
	AllowSubprocess   bool
	MaxMemoryBytes    int64
	MaxExecutionTime  time.Duration
	MaxGoroutines     int
}

// DefaultStrictPolicy returns a hardened, zero-trust sandbox configuration.
func DefaultStrictPolicy() *SecurityPolicy {
	cwd, _ := os.Getwd()
	return &SecurityPolicy{
		AllowFilesystem:   false,
		AllowedReadRoots:  []string{cwd},
		AllowedWriteRoots: []string{},
		AllowEnv:          false,
		AllowedEnvVars:    []string{"PATH", "LANG", "TZ"},
		AllowNetwork:      false,
		AllowedHosts:      []string{},
		AllowSubprocess:   false,
		MaxMemoryBytes:    128 * 1024 * 1024, // 128MB
		MaxExecutionTime:  10 * time.Second,
		MaxGoroutines:     50,
	}
}

// DefaultPermissivePolicy returns a standard developer mode policy.
func DefaultPermissivePolicy() *SecurityPolicy {
	return &SecurityPolicy{
		AllowFilesystem:   true,
		AllowedReadRoots:  []string{"/"},
		AllowedWriteRoots: []string{"/"},
		AllowEnv:          true,
		AllowedEnvVars:    []string{"*"},
		AllowNetwork:      true,
		AllowedHosts:      []string{"*"},
		AllowSubprocess:   true,
		MaxMemoryBytes:    1024 * 1024 * 1024, // 1GB
		MaxExecutionTime:  300 * time.Second,
		MaxGoroutines:     1000,
	}
}

// Clone creates a deep copy of the SecurityPolicy.
func (p *SecurityPolicy) Clone() *SecurityPolicy {
	if p == nil {
		return nil
	}
	cp := *p
	if p.AllowedReadRoots != nil {
		cp.AllowedReadRoots = append([]string(nil), p.AllowedReadRoots...)
	}
	if p.AllowedWriteRoots != nil {
		cp.AllowedWriteRoots = append([]string(nil), p.AllowedWriteRoots...)
	}
	if p.AllowedEnvVars != nil {
		cp.AllowedEnvVars = append([]string(nil), p.AllowedEnvVars...)
	}
	if p.AllowedHosts != nil {
		cp.AllowedHosts = append([]string(nil), p.AllowedHosts...)
	}
	return &cp
}

// SecurityError represents a structured sandbox security violation.
type SecurityError struct {
	Category string
	Message  string
}

func (e *SecurityError) Error() string {
	return fmt.Sprintf("PermissionError: SecurityError: [%s] %s", e.Category, e.Message)
}

// Sandbox enforces security constraints across runtime, stdlib, and FFI boundaries.
type Sandbox struct {
	mu             sync.RWMutex
	Policy         *SecurityPolicy
	ActiveRoutines int
	StartTime      time.Time
}

// Clone creates a deep copy of the Sandbox.
func (s *Sandbox) Clone() *Sandbox {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &Sandbox{
		Policy:         s.Policy.Clone(),
		ActiveRoutines: s.ActiveRoutines,
		StartTime:      s.StartTime,
	}
}

// NewSandbox creates a new security sandbox with the given policy.
func NewSandbox(policy *SecurityPolicy) *Sandbox {
	if policy == nil {
		policy = DefaultPermissivePolicy()
	}
	return &Sandbox{
		Policy:    policy,
		StartTime: time.Now(),
	}
}

// MaxMemoryBytes returns the configured process memory limit.
func (s *Sandbox) MaxMemoryBytes() int64 {
	if s == nil {
		return 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Policy == nil {
		return 0
	}
	return s.Policy.MaxMemoryBytes
}

// resolveExistingPathPrefix canonicalizes existing ancestors of paths whose leaf does not exist yet.
func resolveExistingPathPrefix(path string) (string, bool) {
	path = filepath.Clean(path)
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return filepath.Clean(resolved), true
		}
		if !os.IsNotExist(err) {
			return "", false
		}
		if _, err := os.Lstat(path); err == nil || !os.IsNotExist(err) {
			return "", false
		}
		parent := filepath.Dir(path)
		if parent == path {
			return "", false
		}
		suffix = append(suffix, filepath.Base(path))
		path = parent
	}
}

// isSubPath checks whether target resides securely inside root directory without prefix escapes.
func isSubPath(target, root string) bool {
	absTarget, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false
	}
	absRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return false
	}
	absTarget, ok := resolveExistingPathPrefix(absTarget)
	if !ok {
		return false
	}
	absRoot, ok = resolveExistingPathPrefix(absRoot)
	if !ok {
		return false
	}
	if absRoot == "/" || absRoot == "*" {
		return true
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// CheckFileRead validates that the target path is permitted for reading.
func (s *Sandbox) CheckFileRead(path string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if strings.ContainsRune(path, 0) || strings.Contains(path, "%00") || strings.Contains(path, "\\x00") {
		return &SecurityError{Category: "filesystem", Message: "null byte detected in path"}
	}

	// Check for symlink recursion cycles (infinite recursive symlinks)
	if err := checkSymlinkCycle(path); err != nil {
		return err
	}

	if !s.Policy.AllowFilesystem && len(s.Policy.AllowedReadRoots) == 0 {
		return &SecurityError{Category: "filesystem", Message: fmt.Sprintf("filesystem read access disabled: '%s'", path)}
	}

	for _, root := range s.Policy.AllowedReadRoots {
		if root == "/" || root == "*" {
			return nil
		}
		if isSubPath(path, root) {
			return nil
		}
	}

	if s.Policy.AllowFilesystem && len(s.Policy.AllowedReadRoots) == 0 {
		return nil
	}

	return &SecurityError{Category: "filesystem", Message: fmt.Sprintf("path '%s' is outside allowed read roots", path)}
}

// CheckFileWrite validates that the target path is permitted for modification/writing.
func (s *Sandbox) CheckFileWrite(path string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if strings.ContainsRune(path, 0) || strings.Contains(path, "%00") || strings.Contains(path, "\\x00") {
		return &SecurityError{Category: "filesystem", Message: "null byte detected in path"}
	}

	// Check for symlink recursion cycles (infinite recursive symlinks)
	if err := checkSymlinkCycle(path); err != nil {
		return err
	}

	if !s.Policy.AllowFilesystem || len(s.Policy.AllowedWriteRoots) == 0 {
		return &SecurityError{Category: "filesystem", Message: fmt.Sprintf("filesystem write access disabled: '%s'", path)}
	}

	for _, root := range s.Policy.AllowedWriteRoots {
		if root == "/" || root == "*" {
			return nil
		}
		if isSubPath(path, root) {
			return nil
		}
	}

	return &SecurityError{Category: "filesystem", Message: fmt.Sprintf("path '%s' is outside allowed write roots", path)}
}

// checkSymlinkCycle returns an error if resolving symlinks encounters a cycle loop.
func checkSymlinkCycle(path string) error {
	_, err := filepath.EvalSymlinks(path)
	if err != nil {
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "too many links") ||
			strings.Contains(errStr, "too many levels of symbolic links") ||
			strings.Contains(errStr, "symbolic link loop") ||
			strings.Contains(errStr, "eloop") {
			return &SecurityError{Category: "filesystem", Message: fmt.Sprintf("symlink recursion cycle detected: '%s'", path)}
		}
	}
	return nil
}

// CheckPathAccess validates whether a path is allowed for read or write operations.
func (s *Sandbox) CheckPathAccess(path string, write bool) error {
	if write {
		return s.CheckFileWrite(path)
	}
	return s.CheckFileRead(path)
}

// CheckEnvAccess validates environment variable read permissions.
func (s *Sandbox) CheckEnvAccess(varName string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.Policy.AllowEnv {
		return &SecurityError{Category: "env", Message: fmt.Sprintf("environment variable access disabled: '%s'", varName)}
	}

	for _, allowed := range s.Policy.AllowedEnvVars {
		if allowed == "*" || allowed == varName {
			return nil
		}
	}

	return &SecurityError{Category: "env", Message: fmt.Sprintf("access to environment variable '%s' denied by sandbox", varName)}
}

// CheckNetwork validates network connectivity permissions.
func (s *Sandbox) CheckNetwork(targetHost string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.checkNetworkLocked(targetHost)
}

// CheckNetworkResolvedIP validates both the requested host and one resolved
// address before a connection is made.
func (s *Sandbox) CheckNetworkResolvedIP(targetHost string, ip net.IP) error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if err := s.checkNetworkLocked(targetHost); err != nil {
		return err
	}
	if ip == nil {
		return &SecurityError{Category: "network", Message: fmt.Sprintf("DNS returned an invalid address for '%s'", targetHost)}
	}
	if isRestrictedNetworkIP(ip) && !isExplicitlyAllowedIP(ip, s.Policy.AllowedHosts) {
		return &SecurityError{Category: "network", Message: fmt.Sprintf("access to restricted IP '%s' resolved from '%s' blocked", ip, targetHost)}
	}
	return nil
}

// DialContext resolves a permitted host, validates every result, then dials
// only one of those validated addresses to avoid a second DNS lookup.
func (s *Sandbox) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("invalid network address %q: %w", address, err)
	}
	if port == "" {
		return nil, fmt.Errorf("invalid network address %q: missing port", address)
	}
	if err := s.CheckNetwork(address); err != nil {
		return nil, err
	}

	resolved, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolving network host %q: %w", host, err)
	}
	if len(resolved) == 0 {
		return nil, fmt.Errorf("resolving network host %q: no addresses returned", host)
	}
	for _, addr := range resolved {
		if err := s.CheckNetworkResolvedIP(host, addr.IP); err != nil {
			return nil, err
		}
	}

	dialer := &net.Dialer{}
	var dialErr error
	for _, addr := range resolved {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(addr.String(), port))
		if err == nil {
			return conn, nil
		}
		dialErr = err
	}
	return nil, dialErr
}

func (s *Sandbox) checkNetworkLocked(targetHost string) error {
	if !s.Policy.AllowNetwork {
		return &SecurityError{Category: "network", Message: fmt.Sprintf("network access disabled: connection to '%s' blocked", targetHost)}
	}

	// Strip port if present
	host := targetHost
	var portStr string
	if h, p, err := net.SplitHostPort(targetHost); err == nil {
		host = h
		portStr = p
	} else {
		// Strip square brackets around IPv6 without port: "[::1]" -> "::1"
		if strings.HasPrefix(targetHost, "[") && strings.HasSuffix(targetHost, "]") {
			host = strings.Trim(targetHost, "[]")
		}
	}
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.Trim(host, "[]")

	if strings.HasSuffix(targetHost, ":") {
		return &SecurityError{Category: "network", Message: fmt.Sprintf("invalid port in target '%s'", targetHost)}
	}
	if portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return &SecurityError{Category: "network", Message: fmt.Sprintf("invalid port in target '%s'", targetHost)}
		}
	}

	// A wildcard allows public destinations only. Private destinations require
	// an exact IP entry in AllowedHosts; a wildcard alone never opts them in.
	parsedIP := net.ParseIP(host)
	if parsedIP != nil {
		if isRestrictedNetworkIP(parsedIP) && !isExplicitlyAllowedIP(parsedIP, s.Policy.AllowedHosts) {
			return &SecurityError{Category: "network", Message: fmt.Sprintf("access to restricted IP '%s' blocked", targetHost)}
		}
	} else if looksLikeNonCanonicalIP(host) {
		return &SecurityError{Category: "network", Message: fmt.Sprintf("non-canonical IP address '%s' blocked", targetHost)}
	}

	for _, allowed := range s.Policy.AllowedHosts {
		allowed = strings.TrimSpace(strings.ToLower(allowed))
		if allowed == "*" || allowed == host {
			return nil
		}
		// Subdomain match: e.g. api.example.com allowed if example.com is allowed
		if strings.HasSuffix(host, "."+allowed) {
			return nil
		}
	}

	return &SecurityError{Category: "network", Message: fmt.Sprintf("outbound connection to '%s' not in allowed hosts list", targetHost)}
}

func isExplicitlyAllowedIP(ip net.IP, allowedHosts []string) bool {
	for _, allowed := range allowedHosts {
		allowed = strings.TrimSpace(allowed)
		if parsed := net.ParseIP(strings.Trim(allowed, "[]")); parsed != nil && parsed.Equal(ip) {
			return true
		}
	}
	return false
}

func isRestrictedNetworkIP(ip net.IP) bool {
	return !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() ||
		ip.IsMulticast() || isCarrierGradeNAT(ip) || isCloudMetadata(ip)
}

func isCarrierGradeNAT(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

func looksLikeNonCanonicalIP(host string) bool {
	parts := strings.Split(host, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return false
	}
	for _, part := range parts {
		if part == "" {
			return false
		}
		if strings.HasPrefix(part, "0x") {
			if len(part) == 2 {
				return false
			}
			for _, r := range part[2:] {
				if !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'f') {
					return false
				}
			}
			continue
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func isCloudMetadata(ip net.IP) bool {
	if ip4 := ip.To4(); ip4 != nil {
		// 169.254.0.0/16 (AWS / GCP / Azure IMDS)
		return ip4[0] == 169 && ip4[1] == 254
	}
	return false
}

// CheckSubprocess validates subprocess execution permission.
func (s *Sandbox) CheckSubprocess() error {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if !s.Policy.AllowSubprocess {
		return &SecurityError{Category: "subprocess", Message: "subprocess execution is prohibited in this sandbox"}
	}
	return nil
}

// RegisterGoroutine increments the active concurrency count, enforcing limits.
func (s *Sandbox) RegisterGoroutine() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.Policy.MaxGoroutines > 0 && s.ActiveRoutines >= s.Policy.MaxGoroutines {
		return &SecurityError{Category: "quota", Message: fmt.Sprintf("maximum concurrent goroutines limit (%d) reached", s.Policy.MaxGoroutines)}
	}
	s.ActiveRoutines++
	return nil
}

// UnregisterGoroutine decrements the active concurrency count.
func (s *Sandbox) UnregisterGoroutine() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ActiveRoutines > 0 {
		s.ActiveRoutines--
	}
}

type sandboxCtxKey struct{}

// WithContext stores a Sandbox inside a context.Context.
func WithContext(ctx context.Context, sb *Sandbox) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, sandboxCtxKey{}, sb)
}

// FromContext extracts a Sandbox from a context.Context, or nil if not present.
func FromContext(ctx context.Context) *Sandbox {
	if ctx == nil {
		return nil
	}
	if sb, ok := ctx.Value(sandboxCtxKey{}).(*Sandbox); ok {
		return sb
	}
	return nil
}
