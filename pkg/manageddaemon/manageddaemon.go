// SPDX-License-Identifier: BSD-3-Clause

package manageddaemon

import (
	"fmt"
	"strings"
)

type Spec struct {
	Name              string
	SocketPath        string
	ControlSocketPath string
}

func (s Spec) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("managed daemon name is empty")
	}
	if strings.TrimSpace(s.SocketPath) == "" {
		return fmt.Errorf("managed daemon %s socket path is empty", s.Name)
	}
	return nil
}

func (s Spec) UnixTarget() string {
	return "unix://" + strings.TrimSpace(s.SocketPath)
}

func (s Spec) ControlSocket() string {
	return strings.TrimSpace(s.ControlSocketPath)
}
