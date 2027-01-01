import { createFormField } from '@backstage/plugin-scaffolder-react/alpha';
import { ResourceGroupPicker } from './ResourceGroupPicker';

/** The form field that templates name in `ui:field: ResourceGroupPicker`. */
export const resourceGroupPickerField = createFormField({
  name: 'ResourceGroupPicker',
  component: ResourceGroupPicker,
});
