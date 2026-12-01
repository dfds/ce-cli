package github

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/google/go-github/v93/github"
	"github.com/spf13/cobra"
	"go.dfds.cloud/utils/config"
	"golang.org/x/oauth2"
)

func FixRepoPermissionsCmd(cmd *cobra.Command, args []string) {
	token := config.GetEnvValue("GITHUB_TOKEN", "")
	if token == "" {
		fmt.Println("Missing GITHUB_TOKEN environment variable. Exiting.")
		os.Exit(1)
	}
	ctx := context.Background()
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: token},
	)
	tc := oauth2.NewClient(ctx, ts)
	client, err := github.NewClient(github.WithHTTPClient(tc))
	if err != nil {
		log.Fatal(err)
	}

	var allRepos []*github.Repository
	opt := &github.RepositoryListByOrgOptions{
		ListOptions: github.ListOptions{PerPage: 100},
	}

	for {
		repos, resp, err := client.Repositories.ListByOrg(ctx, "dfds", opt)
		if err != nil {
			log.Fatal(err)
		}
		allRepos = append(allRepos, repos...)
		if resp.NextPage == 0 {
			break
		}
		opt.Page = resp.NextPage
	}

	for _, repo := range allRepos {
		fmt.Println(*repo.Name)
		_, err := client.Teams.AddTeamRepoBySlug(ctx, "dfds", "cloud-engineering", "dfds", *repo.Name, github.AddTeamRepoRequest{Permission: new("admin")})
		if err != nil {
			log.Fatal(err)
		}
	}
}
