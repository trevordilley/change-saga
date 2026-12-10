package cli

import (
	"fmt"
	"io"

	"github.com/twentyideas/changesaga/internal/quality"
)

func qualityBankSet(args []string, out io.Writer, stdin io.Reader) error {
	const name = "quality bank set"
	flags := commandFlags(name, commandUsage[name], out)
	from := flags.String("from", "", "complete test-bank JSON document, or - for stdin")
	dry := flags.Bool("dry-run", false, "validate without publishing")
	jsonOutput := flags.Bool("json", false, "machine-readable mutation")
	if err := flags.Parse(normalizeLivingArgs(args)); err != nil {
		return err
	}
	if flags.NArg() != 1 || *from == "" {
		return fmt.Errorf("usage: %s", commandUsage[name])
	}
	var bank quality.TestBank
	if err := readStrictAuthoringJSON(*from, stdin, &bank); err != nil {
		return err
	}
	result, err := quality.SetBank(flags.Arg(0), bank, *dry)
	if err != nil {
		return err
	}
	return writeQualityMutation(out, name, []quality.MutationResult{result}, *jsonOutput)
}
