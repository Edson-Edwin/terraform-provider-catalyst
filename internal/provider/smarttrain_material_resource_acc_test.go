// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Edson-Edwin/terraform-provider-catalyst/internal/catalyst"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccSmartTrainMaterial(t *testing.T) {
	if os.Getenv("TF_ACC") != "1" || os.Getenv("CATALYST_TEST_ALLOW_SMARTTRAIN_MATERIAL_CREATE") != "1" {
		t.Skip("requires TF_ACC=1 and CATALYST_TEST_ALLOW_SMARTTRAIN_MATERIAL_CREATE=1")
	}
	project := os.Getenv("CATALYST_TEST_PROJECT_ID")
	bot := os.Getenv("CATALYST_TEST_SMARTTRAIN_BOT_ID")
	if !catalyst.ValidID(project) || !catalyst.ValidID(bot) || !catalyst.ValidID(os.Getenv("CATALYST_ORGANIZATION_ID")) ||
		os.Getenv("CATALYST_ENVIRONMENT") != "Development" || os.Getenv("CATALYST_DATA_CENTER") == "" {
		t.Fatal("requires an explicit Development data center, organization, disposable project and empty SmartTrain bot")
	}
	source := os.Getenv("CATALYST_TEST_SMARTTRAIN_URL")
	if !validSmartTrainURL(source) || strings.ContainsAny(source, "?#{}") {
		t.Fatal("CATALYST_TEST_SMARTTRAIN_URL must be a public HTTPS document you control, without query, fragment or template syntax")
	}

	const address = "catalyst_smarttrain_material.test"
	const inventory = "data.catalyst_smarttrain_materials.test"
	const providerConfig = `provider "catalyst" {}`
	list := func(dependency string) string {
		return fmt.Sprintf(`
data "catalyst_smarttrain_materials" "test" {
  project_id = %q
  bot_id     = %q
  %s
}`, project, bot, dependency)
	}
	empty := resource.TestStep{
		Config: providerConfig + list(""),
		Check:  resource.TestCheckResourceAttr(inventory, "materials.#", "0"),
	}
	config := func(title string) string {
		return providerConfig + fmt.Sprintf(`
resource "catalyst_smarttrain_material" "test" {
  project_id = %q
  bot_id     = %q
  url        = %q
  title      = %q
}`, project, bot, source, title) + list("depends_on = ["+address+"]")
	}
	title := "tfacc" + strconv.FormatInt(time.Now().UnixNano(), 36)
	initial, replacement := config(title), config(title+"new")
	var firstID string
	check := func(expectedTitle string) resource.TestCheckFunc {
		return resource.ComposeTestCheckFunc(
			resource.TestCheckResourceAttr(address, "title", expectedTitle),
			resource.TestCheckResourceAttr(address, "creation_pending", "false"),
			resource.TestCheckResourceAttr(inventory, "materials.#", "1"),
			resource.TestCheckResourceAttr(inventory, "materials.0.source", "URL"),
			resource.TestCheckResourceAttr(inventory, "materials.0.title", expectedTitle),
			resource.TestCheckResourceAttrPair(inventory, "materials.0.id", address, "id"),
			resource.TestCheckResourceAttrWith(address, "id", func(id string) error {
				if !catalyst.ValidID(id) {
					return errors.New("invalid SmartTrain material identity")
				}
				if expectedTitle == title {
					firstID = id
				} else if firstID == "" || firstID == id {
					return errors.New("title change did not replace the SmartTrain material")
				}
				return nil
			}),
		)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"catalyst": providerserver.NewProtocol6WithError(New("test")())},
		Steps: []resource.TestStep{
			empty,
			{Config: initial, Check: check(title)},
			{
				ResourceName: address, ImportState: true, ImportStateVerify: true,
				ImportStateIdFunc: func(_ *terraform.State) (string, error) {
					return project + "/" + bot + "/" + firstID, nil
				},
				// Training progresses asynchronously and the service may append a slash.
				ImportStateVerifyIgnore: []string{"status", "url"},
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 || !catalyst.SmartTrainURLMatches(source, states[0].Attributes["url"]) {
						return errors.New("imported SmartTrain material has an unexpected source URL")
					}
					return nil
				},
			},
			{Config: initial, PlanOnly: true},
			{Config: replacement, Check: check(title + "new")},
			{Config: replacement, PlanOnly: true},
			// Destroy the managed record before independently re-reading the bot.
			{Config: providerConfig},
			empty,
		},
	})
}
