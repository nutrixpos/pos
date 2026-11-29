package cmd

import (
	"fmt"

	"github.com/nutrixpos/pos/common"
	"github.com/nutrixpos/pos/modules/core/services"
	"github.com/spf13/cobra"
)

// newDummyCmd returns the `seed dummy` command, which fills an empty database
// with generated inventory, products and categories for development/demo use.
func (sp *SeedProcess) newDummyCmd() *cobra.Command {
	opts := services.DummySeedOptions{
		Products:   1000,
		Categories: 10,
		Materials:  50,
		RNGSeed:    1,
	}

	cmd := &cobra.Command{
		Use:   "dummy",
		Short: "Seed an empty database with dummy inventory, products and categories.",
		Long: `Seed an empty database with generated inventory, products and categories.

The command refuses to run when the materials, categories or recipes collections
already contain documents, so generated data is never mixed with real data.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Keep the embedded FerretDB/SQLite backend flushed on exit.
			defer common.CloseDatabase()

			if len(sp.Config.Databases) == 0 {
				return fmt.Errorf("no database configured: add a database entry to config.yaml first")
			}

			seeder := services.Seeder{
				Logger: sp.Logger,
				Config: sp.Config,
			}

			result, err := seeder.SeedDummyData(opts)
			if err != nil {
				return err
			}

			sp.Logger.Info(fmt.Sprintf(
				"Seeded dummy data: %d materials, %d categories, %d products",
				result.Materials, result.Categories, result.Products,
			))

			return nil
		},
	}

	cmd.Flags().IntVar(&opts.Products, "products", 1000, "number of dummy products to create")
	cmd.Flags().IntVar(&opts.Categories, "categories", 10, "number of dummy categories to create")
	cmd.Flags().IntVar(&opts.Materials, "materials", 50, "number of dummy inventory materials to create")
	cmd.Flags().Int64Var(&opts.RNGSeed, "rng-seed", 1, "seed for deterministic data generation")

	return cmd
}
