package cmd

import (
	"fmt"

	"github.com/nutrixpos/pos/common"
	"github.com/nutrixpos/pos/modules/core/services"
	"github.com/spf13/cobra"
)

// newDummyCmd returns the `seed dummy` command, which fills an empty database
// with generated inventory, products, categories, users and customers for development/demo use.
func (sp *SeedProcess) newDummyCmd() *cobra.Command {
	opts := services.DummySeedOptions{
		Products:   1000,
		Categories: 10,
		Materials:  50,
		Users:      2,
		Customers:  20,
		RNGSeed:    1,
	}

	cmd := &cobra.Command{
		Use:   "dummy",
		Short: "Seed an empty database with dummy inventory, products, categories, users and customers.",
		Long: `Seed an empty database with generated inventory, products, categories, users and customers.

The command refuses to run when the materials, categories, recipes, users or
customers collections already contain documents, so generated data is never
mixed with real data.

Seeded accounts: admin / admin123 (superuser), cashier / cashier123 (cashier).
Additional generated users (user003...) use password demo1234.`,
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
				"Seeded dummy data: %d materials, %d categories, %d products, %d users, %d customers",
				result.Materials, result.Categories, result.Products, result.Users, result.Customers,
			))

			return nil
		},
	}

	cmd.Flags().IntVar(&opts.Products, "products", 1000, "number of dummy products to create")
	cmd.Flags().IntVar(&opts.Categories, "categories", 10, "number of dummy categories to create")
	cmd.Flags().IntVar(&opts.Materials, "materials", 50, "number of dummy inventory materials to create")
	cmd.Flags().IntVar(&opts.Users, "users", 2, "number of dummy users to create (includes admin and cashier)")
	cmd.Flags().IntVar(&opts.Customers, "customers", 20, "number of dummy customers to create")
	cmd.Flags().Int64Var(&opts.RNGSeed, "rng-seed", 1, "seed for deterministic data generation")

	return cmd
}
