//go:build windows

package system

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type LocalUserInfo struct {
	Username string `json:"username"`
	IsAdmin  bool   `json:"is_admin"`
	Status   string `json:"status"`
}

type InstalledSoftwareInfo struct {
	Name            string `json:"name"`
	Version         string `json:"version"`
	Publisher       string `json:"publisher"`
	InstallDate     string `json:"install_date"`
	UninstallString string `json:"uninstall_string,omitempty"`
	MSIProductCode  string `json:"-"`
	InstallLocation string `json:"-"`
	DisplayIcon     string `json:"-"`
	machineKeyPath  string
}

type win32ComputerSystemIdentity struct {
	Manufacturer string
	Model        string
}

type win32ComputerSystemUser struct {
	UserName string
}

type win32BIOS struct {
	SerialNumber string
}

type win32ComputerSystemProduct struct {
	IdentifyingNumber string
	Name              string
	Vendor            string
}

type win32SystemEnclosure struct {
	SerialNumber string
}

type win32UserAccount struct {
	Name     string
	Disabled bool
	Lockout  bool
}

type win32GroupUser struct {
	GroupComponent string
	PartComponent  string
}

const maxInstalledSoftwareEntries = 150

func collectExtendedInventory() (manufacturer, model, serialNumber, currentUser string, localUsers []LocalUserInfo, installedSoftware []InstalledSoftwareInfo, err error) {
	manufacturer, model = collectSystemProduct()
	serialNumber = collectSerialNumber()
	currentUser = collectCurrentUser()
	localUsers = collectLocalUsers()
	installedSoftware = collectInstalledSoftware()
	return manufacturer, model, serialNumber, currentUser, localUsers, installedSoftware, nil
}

func collectSystemProduct() (manufacturer, model string) {
	var systems []win32ComputerSystemIdentity
	if err := wmi.Query("SELECT Manufacturer, Model FROM Win32_ComputerSystem", &systems); err == nil && len(systems) > 0 {
		manufacturer = strings.TrimSpace(systems[0].Manufacturer)
		model = strings.TrimSpace(systems[0].Model)
	}

	if isGenericModel(model) {
		var products []win32ComputerSystemProduct
		if err := wmi.Query("SELECT Name, Vendor FROM Win32_ComputerSystemProduct", &products); err == nil && len(products) > 0 {
			if name := strings.TrimSpace(products[0].Name); name != "" && !isGenericModel(name) {
				model = name
			}
			if manufacturer == "" {
				manufacturer = strings.TrimSpace(products[0].Vendor)
			}
		}

		var boards []win32BaseBoard
		if err := wmi.Query("SELECT Product, Manufacturer FROM Win32_BaseBoard", &boards); err == nil && len(boards) > 0 {
			if product := strings.TrimSpace(boards[0].Product); product != "" && !isGenericModel(product) {
				model = product
			}
			if manufacturer == "" {
				manufacturer = strings.TrimSpace(boards[0].Manufacturer)
			}
		}
	}

	return manufacturer, model
}

func isGenericModel(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "system product name", "default string", "to be filled by o.e.m.", "product name":
		return true
	default:
		return false
	}
}

func collectSerialNumber() string {
	candidates := []func() string{
		collectSerialFromWMIC,
		collectSerialFromPowerShell,
		collectSerialFromBIOS,
		collectSerialFromComputerSystemProduct,
		collectSerialFromBaseBoard,
		collectSerialFromSystemEnclosure,
	}

	for _, source := range candidates {
		if serial := source(); serial != "" {
			return serial
		}
	}
	return ""
}

func collectSerialFromWMIC() string {
	cmd := exec.Command("wmic", "bios", "get", "serialnumber")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return parseWMICSerialOutput(string(output))
}

func collectSerialFromPowerShell() string {
	script := "(Get-CimInstance -ClassName Win32_BIOS | Select-Object -First 1 -ExpandProperty SerialNumber)"
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	return normalizeSerial(string(output))
}

func parseWMICSerialOutput(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.EqualFold(line, "SerialNumber") {
			continue
		}
		if serial := normalizeSerial(line); serial != "" {
			return serial
		}
	}
	return ""
}

func collectSerialFromComputerSystemProduct() string {
	var products []win32ComputerSystemProduct
	if err := wmi.Query("SELECT IdentifyingNumber FROM Win32_ComputerSystemProduct", &products); err != nil {
		return ""
	}
	for _, product := range products {
		if serial := normalizeSerial(product.IdentifyingNumber); serial != "" {
			return serial
		}
	}
	return ""
}

func collectSerialFromBaseBoard() string {
	var boards []win32BaseBoard
	if err := wmi.Query("SELECT SerialNumber FROM Win32_BaseBoard", &boards); err != nil {
		return ""
	}
	for _, board := range boards {
		if serial := normalizeSerial(board.SerialNumber); serial != "" {
			return serial
		}
	}
	return ""
}

func collectSerialFromSystemEnclosure() string {
	var enclosures []win32SystemEnclosure
	if err := wmi.Query("SELECT SerialNumber FROM Win32_SystemEnclosure", &enclosures); err != nil {
		return ""
	}
	for _, enclosure := range enclosures {
		if serial := normalizeSerial(enclosure.SerialNumber); serial != "" {
			return serial
		}
	}
	return ""
}

func collectSerialFromBIOS() string {
	var biosEntries []win32BIOS
	if err := wmi.Query("SELECT SerialNumber FROM Win32_BIOS", &biosEntries); err != nil {
		return ""
	}
	for _, entry := range biosEntries {
		if serial := normalizeSerial(entry.SerialNumber); serial != "" {
			return serial
		}
	}
	return ""
}

func collectCurrentUser() string {
	if username := collectLoggedOnUserFromWMI(); username != "" {
		return username
	}
	return collectLoggedOnUserFromQueryUser()
}

func collectLoggedOnUserFromWMI() string {
	var systems []win32ComputerSystemUser
	if err := wmi.Query("SELECT UserName FROM Win32_ComputerSystem", &systems); err != nil || len(systems) == 0 {
		return ""
	}
	return normalizeInteractiveUsername(systems[0].UserName)
}

func collectLoggedOnUserFromQueryUser() string {
	cmd := exec.Command("query.exe", "user")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}

	username := parseQueryUserOutput(string(output))
	if username == "" {
		return ""
	}

	if strings.Contains(username, `\`) {
		return normalizeInteractiveUsername(username)
	}

	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		return normalizeInteractiveUsername(username)
	}

	return normalizeInteractiveUsername(hostname + `\` + username)
}

func parseQueryUserOutput(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "USERNAME") {
			continue
		}
		line = strings.TrimPrefix(strings.TrimSpace(line), ">")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		username := strings.TrimSpace(fields[0])
		if username == "" || strings.EqualFold(username, "console") {
			continue
		}
		return username
	}
	return ""
}

func normalizeInteractiveUsername(raw string) string {
	username := strings.TrimSpace(raw)
	if username == "" {
		return ""
	}
	if strings.HasSuffix(username, "$") {
		return ""
	}
	lower := strings.ToLower(username)
	if lower == "system" || lower == "local service" || lower == "network service" {
		return ""
	}
	return username
}

func collectLocalUsers() []LocalUserInfo {
	adminUsers := collectAdministratorUsernames()
	localAccounts := collectLocalAccounts(adminUsers)
	profileUsers := collectProfileUsers(adminUsers)
	return mergeLocalUsers(localAccounts, profileUsers)
}

func collectLocalAccounts(adminUsers map[string]bool) []LocalUserInfo {
	var accounts []win32UserAccount
	if err := wmi.Query("SELECT Name, Disabled, Lockout FROM Win32_UserAccount WHERE LocalAccount=TRUE", &accounts); err != nil {
		return nil
	}

	users := make([]LocalUserInfo, 0, len(accounts))
	for _, account := range accounts {
		name := strings.TrimSpace(account.Name)
		if name == "" {
			continue
		}

		status := "active"
		switch {
		case account.Lockout:
			status = "locked"
		case account.Disabled:
			status = "disabled"
		}

		users = append(users, LocalUserInfo{
			Username: name,
			IsAdmin:  isAdminUsername(name, adminUsers),
			Status:   status,
		})
	}
	return users
}

func collectAdministratorUsernames() map[string]bool {
	admins := make(map[string]bool)
	var groupUsers []win32GroupUser
	if err := wmi.Query("SELECT GroupComponent, PartComponent FROM Win32_GroupUser", &groupUsers); err != nil {
		return admins
	}

	for _, entry := range groupUsers {
		if !strings.Contains(entry.GroupComponent, `Name="Administrators"`) {
			continue
		}
		username := extractWMIComponentName(entry.PartComponent)
		if username != "" {
			admins[username] = true
		}
		if domain := extractWMIComponentField(entry.PartComponent, "Domain"); domain != "" && username != "" {
			admins[domain+`\`+username] = true
		}
	}
	return admins
}

func extractWMIComponentField(component, field string) string {
	marker := field + `="`
	start := strings.Index(component, marker)
	if start < 0 {
		return ""
	}
	start += len(marker)
	end := strings.Index(component[start:], `"`)
	if end < 0 {
		return ""
	}
	return component[start : start+end]
}

func extractWMIComponentName(component string) string {
	const marker = `Name="`
	start := strings.Index(component, marker)
	if start < 0 {
		return ""
	}
	start += len(marker)
	end := strings.Index(component[start:], `"`)
	if end < 0 {
		return ""
	}
	return component[start : start+end]
}

func collectInstalledSoftware() []InstalledSoftwareInfo {
	return collectSoftwareFromRoots(registry.LOCAL_MACHINE, registry.CURRENT_USER)
}

// CollectMachineSoftware reads the machine-wide uninstall registry.
func CollectMachineSoftware() []InstalledSoftwareInfo {
	return collectSoftwareFromRoots(registry.LOCAL_MACHINE)
}

// MachineSoftwareRegistrationPresent checks the exact registry key after uninstall.
func MachineSoftwareRegistrationPresent(app InstalledSoftwareInfo) (bool, error) {
	if app.machineKeyPath == "" {
		return false, fmt.Errorf("machine uninstall registry key is unknown")
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, app.machineKeyPath, registry.QUERY_VALUE)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	key.Close()
	return true, nil
}

func collectSoftwareFromRoots(roots ...registry.Key) []InstalledSoftwareInfo {
	seen := make(map[string]struct{})
	items := make([]InstalledSoftwareInfo, 0, 64)

	paths := []string{
		`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`,
		`SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
	}

	for _, root := range roots {
		for _, path := range paths {
			appendSoftwareFromRegistry(root, path, seen, &items)
			if len(items) >= maxInstalledSoftwareEntries {
				return items
			}
		}
	}

	return items
}

func appendSoftwareFromRegistry(root registry.Key, path string, seen map[string]struct{}, items *[]InstalledSoftwareInfo) {
	key, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return
	}
	defer key.Close()

	names, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return
	}

	for _, subKeyName := range names {
		if len(*items) >= maxInstalledSoftwareEntries {
			return
		}

		subKey, err := registry.OpenKey(key, subKeyName, registry.QUERY_VALUE)
		if err != nil {
			continue
		}

		displayName, _, err := subKey.GetStringValue("DisplayName")
		if err != nil || strings.TrimSpace(displayName) == "" {
			subKey.Close()
			continue
		}

		systemComponent, _, _ := subKey.GetIntegerValue("SystemComponent")
		if systemComponent == 1 {
			subKey.Close()
			continue
		}

		version, _, _ := subKey.GetStringValue("DisplayVersion")
		publisher, _, _ := subKey.GetStringValue("Publisher")
		installDate := formatInstallDate(subKey)
		uninstallString := readUninstallString(subKey)
		machineKeyPath, msiProductCode := "", ""
		var installLocation, displayIcon string
		if root == registry.LOCAL_MACHINE {
			installLocation, _, _ = subKey.GetStringValue("InstallLocation")
			displayIcon, _, _ = subKey.GetStringValue("DisplayIcon")
			machineKeyPath = path + `\` + subKeyName
			if msi, _, _ := subKey.GetIntegerValue("WindowsInstaller"); msi == 1 {
				if guid, err := windows.GUIDFromString(subKeyName); err == nil && guid != (windows.GUID{}) {
					msiProductCode = guid.String()
					if uninstallString == "" {
						uninstallString = "MsiExec.exe /X" + msiProductCode
					}
				}
			}
		}

		dedupeKey := strings.ToLower(strings.TrimSpace(displayName) + "|" + strings.TrimSpace(version))
		if _, exists := seen[dedupeKey]; exists {
			subKey.Close()
			continue
		}
		seen[dedupeKey] = struct{}{}

		*items = append(*items, InstalledSoftwareInfo{
			Name:            strings.TrimSpace(displayName),
			Version:         strings.TrimSpace(version),
			Publisher:       strings.TrimSpace(publisher),
			InstallDate:     installDate,
			UninstallString: uninstallString,
			MSIProductCode:  msiProductCode,
			InstallLocation: installLocation,
			DisplayIcon:     displayIcon,
			machineKeyPath:  machineKeyPath,
		})
		subKey.Close()
	}
}

func readUninstallString(key registry.Key) string {
	if value, _, err := key.GetStringValue("QuietUninstallString"); err == nil {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	if value, _, err := key.GetStringValue("UninstallString"); err == nil {
		return strings.TrimSpace(value)
	}
	return ""
}

func formatInstallDate(key registry.Key) string {
	raw, _, err := key.GetStringValue("InstallDate")
	if err != nil || len(raw) != 8 {
		return "—"
	}
	parsed, err := time.Parse("20060102", raw)
	if err != nil {
		return raw
	}
	return parsed.Format("2006-01-02")
}

func formatModelLabel(manufacturer, model string) string {
	manufacturer = strings.TrimSpace(manufacturer)
	model = strings.TrimSpace(model)
	switch {
	case manufacturer != "" && model != "":
		return fmt.Sprintf("%s %s", manufacturer, model)
	case model != "":
		return model
	case manufacturer != "":
		return manufacturer
	default:
		return ""
	}
}

// CollectInstalledSoftware returns installed programs from the local registry inventory.
func CollectInstalledSoftware() []InstalledSoftwareInfo {
	return collectInstalledSoftware()
}
