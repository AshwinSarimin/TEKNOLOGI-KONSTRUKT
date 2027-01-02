# Platform model

`model.yaml` is the single source of truth for business units, their Entra
groups and who may request which Promise.

- Change a right or add a business unit: edit `model.yaml`, run
  `ruby scripts/render-model.rb`, commit the model and the rendered files.
- CI runs `ruby scripts/render-model.rb --check` and `tests/platform_model_test.rb`.
  A hand edit of a rendered file fails the check.
- Rendered: `promises/*/rbac.yaml`, the `business-unit-groups` ConfigMap, the
  `platform-people` ConfigMap (from `organization/people/`, for the Headlamp
  Team onboarding form), the Headlamp RBAC and `accessLevels.generated.ts`
  (Backstage). Adding or changing a person file needs a re-render too. Checked, not
  rendered: the business-unit enums, the template access labels, the Backstage
  `Group` entities and `adminBusinessUnit` in the Headlamp plugin.
- People and groups: `organization/` (`groups.yaml`, one `people/<name>.yaml`
  per person). Add a person or change a membership there. Membership is
  `memberOf` in the person's file only; change it together with the person's
  Entra group, because the Entra group decides the rights. Backstage reads these
  files from `main`.
- A new business unit also needs its Entra group (by hand), a Backstage `Group`
  entity and a label value in the Team onboarding enum; the tests name what is missing.
