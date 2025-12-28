package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
)

type Config struct {
	DbUrl           string `json:"db_url"`
	CurrentUserName string `json:"current_user_name"`
}

const configFileName = ".gatorconfig.json"

func getConfigFilePath() (string, error) {
	dirname, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	p := filepath.FromSlash(fmt.Sprintf("%s/%s", dirname, configFileName))
	return p, nil
}

func getCurrentUserName() (string, error) {
	currentUser, err := user.Current()
	if err != nil {
		return "", err
	}
	return currentUser.Username, nil
}

func writeConfig(c *Config) error {
	p, err := getConfigFilePath()
	if err != nil {
		return err
	}

	jsonFile, err := os.Create(p)
	if err != nil {
		return err
	}
	defer jsonFile.Close()

	data, err := json.Marshal(c)
	if err != nil {
		return err
	}

	if _, err := jsonFile.Write(data); err != nil {
		return err
	}

	return jsonFile.Close()
}

func Read() (Config, error) {
	var c Config
	path, err := getConfigFilePath()
	if err != nil {
		return c, err
	}
	jsonfile, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer jsonfile.Close()

	data, err := io.ReadAll(jsonfile)
	if err != nil {
		return c, err
	}

	if err := json.Unmarshal(data, &c); err != nil {
		return c, err
	}

	return c, jsonfile.Close()
}

func (c *Config) SetUser(name string) error {
	var username string
	var err error

	if name == "" {
		username, err = getCurrentUserName()
		if err != nil {
			return err
		}
	} else {
		username = name
	}

	c.CurrentUserName = username

	if err := writeConfig(c); err != nil {
		return err
	}

	return nil
}

func (c Config) String() string {
	jsonData, _ := json.MarshalIndent(c, "", "  ")
	return string(jsonData)
}
