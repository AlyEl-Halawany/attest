import { useState } from 'react';
import { StyleSheet, Text, TextInput, View } from 'react-native';
import { ActionButton, Field, Screen, styles as ui } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { signIn } from '../store/authSlice';
import { color, font, space } from '../theme/tokens';

export function SignInScreen() {
  const dispatch = useAppDispatch();
  const { busy, error } = useAppSelector((state) => state.auth);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');

  return (
    <Screen context="Attest" title="Sign in">
      <View style={styles.body}>
        <Field label="Email">
          <TextInput
            autoCapitalize="none"
            autoComplete="email"
            keyboardType="email-address"
            value={email}
            onChangeText={setEmail}
            placeholder="you@company.com"
            placeholderTextColor={color.inkFaint}
            style={styles.input}
          />
        </Field>
        <Field label="Password">
          <TextInput
            secureTextEntry
            value={password}
            onChangeText={setPassword}
            placeholder="At least 12 characters"
            placeholderTextColor={color.inkFaint}
            style={styles.input}
          />
        </Field>
        {error ? <Text style={styles.error}>{error}</Text> : null}
        <ActionButton title="Sign in" disabled={busy} onPress={() => void dispatch(signIn({ email, password }))} />
        <Text style={styles.note}>
          Inspections are captured on the device. Signing in needs a network; filling a form does not.
        </Text>
      </View>
    </Screen>
  );
}

const styles = StyleSheet.create({
  body: { padding: space.lg, gap: space.xl },
  input: {
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: color.hairlineStrong,
    backgroundColor: color.surface,
    color: color.ink,
    paddingHorizontal: space.md,
    paddingVertical: space.sm + 4,
    fontSize: font.body,
  },
  error: { color: color.danger, fontSize: font.body },
  note: { color: color.inkFaint, fontSize: font.label + 1, lineHeight: 16 },
});

export const _unusedUi = ui;
