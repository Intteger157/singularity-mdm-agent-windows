package config

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/brand"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const credentialKeyPath = brand.RegistryKeyPath + `\Credentials`

func readAuthToken() (string, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, credentialKeyPath, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return "", err
	}
	defer key.Close()

	return readAuthTokenFromKey(key)
}

func readAuthTokenFromKey(key registry.Key) (string, error) {
	ciphertext, _, err := key.GetBinaryValue(registryAuthToken)
	if err != nil {
		return "", err
	}
	if len(ciphertext) == 0 {
		return "", fmt.Errorf("empty protected credential")
	}
	input := windows.DataBlob{Size: uint32(len(ciphertext)), Data: &ciphertext[0]}
	var output windows.DataBlob
	if err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return "", err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	return string(unsafe.Slice(output.Data, output.Size)), nil
}

// SaveAuthToken protects the device credential for the identity running the agent.
func SaveAuthToken(token string) error {
	if token == "" {
		return fmt.Errorf("empty device credential")
	}
	plaintext := []byte(token)
	defer clear(plaintext)

	input := windows.DataBlob{Size: uint32(len(plaintext)), Data: &plaintext[0]}
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output); err != nil {
		return fmt.Errorf("protect device credential: %w", err)
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))

	const access = registry.QUERY_VALUE | registry.SET_VALUE | registry.WOW64_64KEY | windows.READ_CONTROL | windows.WRITE_DAC
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, credentialKeyPath, access)
	if err != nil {
		return fmt.Errorf("open credential store: %w", err)
	}
	defer key.Close()

	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;KA;;;SY)(A;;KA;;;BA)")
	if err != nil {
		return err
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	if err := windows.SetSecurityInfo(windows.Handle(key), windows.SE_REGISTRY_KEY, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		return fmt.Errorf("restrict credential store: %w", err)
	}
	if err := key.SetBinaryValue(registryAuthToken, unsafe.Slice(output.Data, output.Size)); err != nil {
		return fmt.Errorf("save protected credential: %w", err)
	}

	stored, err := readAuthTokenFromKey(key)
	if err != nil {
		return fmt.Errorf("read back protected credential: %w", err)
	}
	if stored != token {
		return fmt.Errorf("protected credential verification failed")
	}
	return nil
}

// RemoveLegacyCredential removes plaintext values after the replacement is usable.
func RemoveLegacyCredential(name string) error {
	var errs []error
	for _, path := range brand.RegistryKeyPaths() {
		key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		err = key.DeleteValue(name)
		key.Close()
		if err != nil && !errors.Is(err, registry.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
