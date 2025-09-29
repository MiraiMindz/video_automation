/*******************************************************************************
 *
 * Copyright © 2025 BRUNO BARRETO <viralnetwork-dev-bruno@outlook.com>
 *
*******************************************************************************/

package cmd

import (
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/charmbracelet/glamour"
)



// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "video_generator",
	Short: "This script/web-server automates the creation of videos using SOTA models",
	Long: `This is a CLI tool and web server that automates the creation of videos using state-of-the-art (SOTA) models.
	
	You can create a custom flow using multiples AI modules and chaining to generate a video automatically to mass-production.`,
	// Uncomment the following line if your bare application
	// has an action associated with it:
	// Run: func(cmd *cobra.Command, args []string) { },
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	// 1. Add the custom template function. This is a global registration.
	cobra.AddTemplateFunc("markdown", renderMarkdownFunc)

	// 2. Create the new template string.
	// We get the existing template and pipe the descriptions through our function.
	newTemplate := strings.Replace(rootCmd.HelpTemplate(), "{{.Short}}", "{{.Short | markdown}}", 1)
	newTemplate = strings.Replace(newTemplate, "{{.Long}}", "{{.Long | markdown}}", 1)
    newTemplate = strings.Replace(newTemplate, "{{.UseLine}}", "{{.UseLine | markdown}}", 1)

	// 3. Set it on the root command.
	rootCmd.SetHelpTemplate(newTemplate)


	// Here you will define your flags and configuration settings.
	// Cobra supports persistent flags, which, if defined here,
	// will be global for your application.

	// rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.video_generator.yaml)")

	// Cobra also supports local flags, which will only run
	// when this action is called directly.
	rootCmd.Flags().BoolP("toggle", "t", false, "Help message for toggle")
}

// renderMarkdown creates a glamour renderer and processes the input string.
func renderMarkdown(in string) (string, error) {
	renderer, err := glamour.NewTermRenderer(glamour.WithAutoStyle())
	if err != nil {
		return "", err
	}
	out, err := renderer.Render(in)
	if err != nil {
		return "", err
	}
	return out, nil
}

func renderMarkdownFunc(s string) string {
	out, err := renderMarkdown(s)
	if err != nil {
		return s
	}
	return out
}
