import { TextField } from '@mui/material';
import type { SelectOption } from './SelectField';

export interface MultiSelectFieldProps {
  name: string;
  label: string;
  /** The values of the chosen options. */
  value: string[];
  options: SelectOption[];
  onChange: (name: string, value: string[]) => void;
  error?: string;
  helperText?: string;
  required?: boolean;
}

/** A select with a fixed list of options where several can be chosen (native multiple select). */
export default function MultiSelectField({
  name,
  label,
  value,
  options,
  onChange,
  error,
  helperText,
  required,
}: MultiSelectFieldProps) {
  return (
    <TextField
      select
      id={`field-${name}`}
      name={name}
      label={label}
      value={value}
      onChange={event =>
        onChange(
          name,
          Array.from((event.target as unknown as HTMLSelectElement).selectedOptions, o => o.value)
        )
      }
      error={!!error}
      helperText={error ?? helperText}
      required={required}
      size="small"
      fullWidth
      SelectProps={{ native: true, multiple: true }}
      InputLabelProps={{ shrink: true }}
    >
      {options.map(option => (
        <option key={option.value} value={option.value}>
          {option.label ?? option.value}
        </option>
      ))}
    </TextField>
  );
}
