// Copyright (c) Microsoft Corporation.
// Licensed under the MIT license.

package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	. "github.com/microsoft/go-sqlcmd/cmd/modern/sqlconfig"
	"github.com/microsoft/go-sqlcmd/internal/io/file"
	"github.com/microsoft/go-sqlcmd/internal/io/folder"
	"github.com/microsoft/go-sqlcmd/internal/pal"
)

var config Sqlconfig
var filename string

// SetFileName sets the filename for the file that the application reads from and
// writes to. The file is created if it does not already exist, and Viper is configured
// to use the given filename.
func SetFileName(name string) {
	if name == "" {
		panic("name is empty")
	}

	if ext := strings.ToLower(filepath.Ext(name)); ext != "" && ext != ".yaml" && ext != ".yml" {
		checkErr(fmt.Errorf("configuration file %q has unsupported extension %q (must be .yaml or .yml)", name, ext))
		return
	}

	filename = name

	file.CreateEmptyIfNotExists(filename)
	configureViper(filename)
}

// SetFileNameForTest points the config at a file named after the test, so tests do not share state.
// It takes the test name rather than a *testing.T so that this package does not import "testing".
func SetFileNameForTest(testName string) {
	SetFileName(pal.FilenameInUserHomeDotDirectory(
		".sqlcmd", "sqlconfig-"+testName))
}

// DefaultFileName returns the default filename for the file that the application
// reads from and writes to. This is typically located in the user's home directory
// under the ".sqlcmd" directory. If an error occurs while attempting to retrieve
// the user's home directory, the function will return an empty string.
func DefaultFileName() (filename string) {
	home, err := os.UserHomeDir()
	if err != nil {
		trace(
			"Error getting user's home directory: %v, will use current directory %q as default",
			err,
			folder.Getwd(),
		)
		home = "."
	}
	filename = filepath.Join(home, ".sqlcmd", "sqlconfig")

	return
}

// Clean resets the application's configuration by setting the Users, Contexts,
// and Endpoints fields to nil, the CurrentContext field to an empty string,
// and saving the updated configuration. This effectively resets the configuration
// to its initial state.
func Clean() {
	config.Users = nil
	config.Contexts = nil
	config.Endpoints = nil
	config.CurrentContext = ""

	Save()
}

// IsEmpty returns a boolean indicating whether the application's configuration
// is empty. The configuration is considered empty if all of the following fields
// are empty or zero-valued: Users, Contexts, Endpoints, and CurrentContext.
// This function can be used to determine whether the configuration has been
// initialized or reset.
func IsEmpty() (isEmpty bool) {
	if len(config.Users) == 0 &&
		len(config.Contexts) == 0 &&
		len(config.Endpoints) == 0 &&
		config.CurrentContext == "" {
		isEmpty = true
	}

	return
}

// AddContextWithContainer adds a new context to the application's configuration
// with the given parameters. The context is associated with a container
// identified by its container ID. If any of the required parameters (i.e. containerId,
// imageName, portNumber, username, password, contextName) are empty or
// zero-valued, the function will panic. The function also ensures that the given
// contextName and username are unique, and it encrypts the password if
// requested. The updated configuration is saved to file.
func AddContextWithContainer(
	contextName string,
	imageName string,
	portNumber int,
	containerId string,
	username string,
	password string,
	passwordEncryption string,
) {
	if containerId == "" {
		panic("containerId must be provided")
	}
	if imageName == "" {
		panic("imageName must be provided")
	}
	if portNumber == 0 {
		panic("portNumber must be non-zero")
	}
	if username == "" {
		panic("username must be provided")
	}
	if password == "" {
		panic("password must be provided")
	}
	if contextName == "" {
		panic("contextName must be provided")
	}

	contextName = FindUniqueContextName(contextName, username)
	endPointName := FindUniqueEndpointName(contextName)
	userName := username + "@" + contextName

	config.CurrentContext = contextName

	config.Endpoints = append(config.Endpoints, Endpoint{
		AssetDetails: &AssetDetails{
			ContainerDetails: &ContainerDetails{
				Id:    containerId,
				Image: imageName},
		},
		EndpointDetails: EndpointDetails{
			Address: "127.0.0.1",
			Port:    portNumber,
		},
		Name: endPointName,
	})

	config.Contexts = append(config.Contexts, Context{
		ContextDetails: ContextDetails{
			Endpoint: endPointName,
			User:     &userName,
		},
		Name: contextName,
	})

	user := User{
		AuthenticationType: "basic",
		BasicAuth: &BasicAuthDetails{
			Username:           username,
			PasswordEncryption: passwordEncryption,
			Password:           encryptCallback(password, passwordEncryption),
		},
		Name: userName,
	}

	config.Users = append(config.Users, user)

	Save()
}

// RedactedConfig function returns a Sqlconfig struct with the Users field
// having their BasicAuth password field either replaced with the decrypted
// password or the string "REDACTED", depending on the value of the raw
// parameter. This allows the caller to either get the full password or a
// redacted version, where the password is hidden.
func RedactedConfig(raw bool) (c Sqlconfig) {
	c = config
	for i := range c.Users {
		user := c.Users[i]
		if user.AuthenticationType == "basic" {
			if raw {
				user.BasicAuth.Password = decryptCallback(
					user.BasicAuth.Password,
					user.BasicAuth.PasswordEncryption,
				)
			} else {
				user.BasicAuth.Password = "REDACTED"
			}
		}
	}

	return
}
