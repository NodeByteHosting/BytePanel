package servers

type Capabilities struct {
	Panel   bool
	Actions bool
}

var known = map[string]Capabilities{
	bytePanel:       {Actions: true},
	"CPanel":        {Actions: true},
	"Convoy":        {Actions: true},
	"DirectAdmin":   {Actions: true},
	"Enhance":       {Actions: true},
	"Hetzner":       {Actions: true},
	"HetznerRobot":  {Actions: true},
	"Linode":        {Actions: true},
	"ObjectStorage": {Actions: true},
	"Plesk":         {},
	"Pterodactyl":   {Panel: true, Actions: true},
	"Virtfusion":    {Panel: true, Actions: true},
	"Virtualizor":   {Actions: true},
}

func For(extension string) Capabilities {
	return known[extension]
}
