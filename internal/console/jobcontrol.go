package console

import (
	"fmt"
)

// jobControllerName is process 1's name in a multiuser system, as VMS
// names the job controller.
const jobControllerName = "JOB_CONTROL"

// BecomeJobController makes process 1 a multiuser system's job
// controller, after boot (docs/planning/PHASE-145 - the system loop.md,
// Decision 3): it is renamed JOB_CONTROL and gives up the console
// terminal, which the operator's session takes. It keeps the identity
// boot gave it, SYSTEM's, with no login recorded: a login would be
// counted in SYSTEM's account, whose own last-login lines the operator
// then reads. It still owns what is the system's (the batch jobs it
// starts, the interactive processes it creates, the mounts, the page
// file). The system loop (RunSystem) then parks it.
func (c *Console) BecomeJobController() error {
	if c.RTL == nil {
		return fmt.Errorf("there is no system to control")
	}

	if st := c.RTL.BecomeJobController(jobControllerName); st&1 == 0 {
		return fmt.Errorf("process 1 can't be named %s: %s", jobControllerName, c.RTL.StatusText(st))
	}

	return nil
}
