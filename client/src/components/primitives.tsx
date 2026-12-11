import type { ReactNode } from 'react';
import { Pressable, StyleSheet, Text, View, type ViewStyle } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { color, font, space } from '../theme/tokens';

export function Screen({
  context,
  title,
  right,
  children,
}: {
  context: string;
  title: string;
  right?: ReactNode;
  children: ReactNode;
}) {
  return (
    <SafeAreaView style={styles.screen} edges={['top', 'left', 'right']}>
      <View style={styles.header}>
        <View style={styles.headerText}>
          <Text style={styles.context}>{context.toUpperCase()}</Text>
          <Text style={styles.title}>{title}</Text>
        </View>
        {right}
      </View>
      <View style={styles.hairline} />
      {children}
    </SafeAreaView>
  );
}

export function Hairline({ strong = false }: { strong?: boolean }) {
  return <View style={[styles.hairline, strong ? styles.hairlineStrong : null]} />;
}

export function Label({ children }: { children: ReactNode }) {
  return <Text style={styles.label}>{String(children).toUpperCase()}</Text>;
}

export function Mono({ children, tone = 'ink' }: { children: ReactNode; tone?: 'ink' | 'muted' | 'accent' | 'danger' }) {
  const tones = { ink: color.ink, muted: color.inkMuted, accent: color.accent, danger: color.danger };
  return <Text style={[styles.mono, { color: tones[tone] }]}>{children}</Text>;
}

export function Row({
  children,
  onPress,
  style,
}: {
  children: ReactNode;
  onPress?: () => void;
  style?: ViewStyle;
}) {
  if (!onPress) return <View style={[styles.row, style]}>{children}</View>;
  return (
    <Pressable onPress={onPress} style={({ pressed }) => [styles.row, pressed ? styles.rowPressed : null, style]}>
      {children}
    </Pressable>
  );
}

export function ActionButton({
  title,
  onPress,
  kind = 'primary',
  disabled = false,
}: {
  title: string;
  onPress: () => void;
  kind?: 'primary' | 'danger' | 'ghost';
  disabled?: boolean;
}) {
  const palette = {
    primary: { background: color.accent, border: color.accent, text: color.accentInk },
    danger: { background: 'transparent', border: color.danger, text: color.danger },
    ghost: { background: 'transparent', border: color.hairlineStrong, text: color.ink },
  }[kind];

  return (
    <Pressable
      accessibilityRole="button"
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [
        styles.action,
        { backgroundColor: palette.background, borderColor: palette.border },
        pressed ? styles.rowPressed : null,
        disabled ? styles.disabled : null,
      ]}
    >
      <Text style={[styles.actionText, { color: palette.text }]}>{title.toUpperCase()}</Text>
    </Pressable>
  );
}

export function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <View style={styles.field}>
      <Label>{label}</Label>
      {children}
    </View>
  );
}

export function Pill({ text, tone = 'neutral' }: { text: string; tone?: 'neutral' | 'accent' | 'warn' | 'danger' | 'ok' }) {
  const tones = {
    neutral: { border: color.hairlineStrong, text: color.inkMuted },
    accent: { border: color.accent, text: color.accent },
    warn: { border: color.warning, text: color.warning },
    danger: { border: color.danger, text: color.danger },
    ok: { border: color.ok, text: color.ok },
  }[tone];
  return (
    <View style={[styles.pill, { borderColor: tones.border }]}>
      <Text style={[styles.pillText, { color: tones.text }]}>{text.toUpperCase()}</Text>
    </View>
  );
}

export const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: color.base },
  header: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    justifyContent: 'space-between',
    paddingHorizontal: space.lg,
    paddingTop: space.md,
    paddingBottom: space.md,
    gap: space.md,
  },
  headerText: { flexShrink: 1 },
  context: { color: color.inkMuted, fontSize: font.micro, letterSpacing: 1.6 },
  title: { color: color.ink, fontSize: font.title, fontWeight: '600', marginTop: 2 },
  hairline: { height: StyleSheet.hairlineWidth, backgroundColor: color.hairline },
  hairlineStrong: { backgroundColor: color.hairlineStrong },
  label: { color: color.inkMuted, fontSize: font.label, letterSpacing: 1.4 },
  mono: { fontSize: font.mono, fontVariant: ['tabular-nums'] },
  row: {
    paddingHorizontal: space.lg,
    paddingVertical: space.md,
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: space.md,
  },
  rowPressed: { opacity: 0.6 },
  action: {
    borderWidth: StyleSheet.hairlineWidth,
    paddingVertical: space.md + 2,
    alignItems: 'center',
  },
  actionText: { fontSize: font.label + 1, letterSpacing: 1.2, fontWeight: '700' },
  disabled: { opacity: 0.4 },
  field: { gap: space.xs + 2 },
  pill: { borderWidth: StyleSheet.hairlineWidth, paddingHorizontal: space.sm, paddingVertical: 3 },
  pillText: { fontSize: font.micro, letterSpacing: 1.1 },
});
