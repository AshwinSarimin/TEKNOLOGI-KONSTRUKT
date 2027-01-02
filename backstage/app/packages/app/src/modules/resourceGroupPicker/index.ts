import { createFrontendModule } from '@backstage/frontend-plugin-api';
import { FormFieldBlueprint } from '@backstage/plugin-scaffolder-react/alpha';

// Adds the custom field ResourceGroupPicker to the scaffolder. Templates use it
// with `ui:field: ResourceGroupPicker` (backstage/templates/).
export const resourceGroupPickerModule = createFrontendModule({
  pluginId: 'scaffolder',
  extensions: [
    FormFieldBlueprint.make({
      name: 'resource-group-picker',
      params: {
        field: () => import('./field').then(m => m.resourceGroupPickerField),
      },
    }),
  ],
});
