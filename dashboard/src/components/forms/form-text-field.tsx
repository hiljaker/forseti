"use client";

import TextField, { type TextFieldProps } from "@mui/material/TextField";
import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";

type FormTextFieldProps<TFieldValues extends FieldValues> = Omit<
  TextFieldProps,
  "name" | "value" | "onChange" | "error" | "helperText"
> & {
  control: Control<TFieldValues>;
  name: FieldPath<TFieldValues>;
  helperText?: string | undefined;
};

export function FormTextField<TFieldValues extends FieldValues>({
  control,
  name,
  helperText,
  ...props
}: FormTextFieldProps<TFieldValues>) {
  return (
    <Controller
      control={control}
      name={name}
      render={({
        field: { ref, value, onChange, onBlur, name: fieldName },
        fieldState: { error },
      }) => {
        const inputValue =
          typeof value === "string" || typeof value === "number" ? value : "";
        return (
          <TextField
            {...props}
            inputRef={ref}
            name={fieldName}
            value={inputValue}
            onChange={onChange}
            onBlur={onBlur}
            error={Boolean(error)}
            helperText={error?.message ?? helperText}
          />
        );
      }}
    />
  );
}
