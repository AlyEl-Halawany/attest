import { useEffect, useState } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import { Hairline, Label, Pill, Screen } from '../components/primitives';
import { api } from '../api/client';
import type { Inspection } from '../api/types';
import { color, font, space } from '../theme/tokens';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../navigation/types';

export function InspectionScreen({ route }: NativeStackScreenProps<RootStackParamList, 'Inspection'>) {
  const [inspection, setInspection] = useState<Inspection | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .getInspection(route.params.inspectionId)
      .then(setInspection)
      .catch((failure: Error) => setError(failure.message));
  }, [route.params.inspectionId]);

  if (error) {
    return (
      <Screen context="Inspection" title="Unavailable">
        <Text style={styles.note}>{error}</Text>
      </Screen>
    );
  }
  if (!inspection) {
    return (
      <Screen context="Inspection" title="Loading">
        <Text style={styles.note}>Reading from the server.</Text>
      </Screen>
    );
  }

  const conflicts = inspection.conflicts ?? [];

  return (
    <Screen context={`${inspection.template.key} v${inspection.template.version}`} title="Record">
      <ScrollView contentContainerStyle={styles.body}>
        <View style={styles.meta}>
          <Label>Status</Label>
          <Pill text={inspection.status} tone={inspection.status === 'reviewed' ? 'ok' : 'accent'} />
          <Label>Revision</Label>
          <Text style={styles.value}>{inspection.rev}</Text>
          <Label>Captured</Label>
          <Text style={styles.value}>{new Date(inspection.started_at ?? new Date().toISOString()).toLocaleString()}</Text>
          <Label>Reviewer verdict</Label>
          <Text style={styles.value}>{inspection.severity ?? 'not reviewed'}</Text>
        </View>
        <Hairline strong />

        {Object.entries(inspection.values ?? {}).map(([key, value]) => (
          <View key={key} style={styles.answer}>
            <Text style={styles.key}>{key}</Text>
            <Text style={styles.value}>{describe(value)}</Text>
          </View>
        ))}

        {conflicts.length > 0 ? (
          <>
            <Hairline strong />
            <Label>{`Conflicts kept for review (${conflicts.length})`}</Label>
            {conflicts.map((conflict) => (
              <View key={`${conflict.field_key}-${conflict.detected_at}`} style={styles.conflict}>
                <Text style={styles.key}>{conflict.field_key}</Text>
                <Text style={styles.value}>{`kept: ${describe(conflict.winning_value ?? {})}`}</Text>
                <Text style={styles.lost}>{`overwritten: ${describe(conflict.losing_value ?? {})}`}</Text>
                <Text style={styles.meta2}>{`device ${conflict.client_id ?? 'unknown'} · ${conflict.resolution ?? ''}`}</Text>
              </View>
            ))}
          </>
        ) : null}
      </ScrollView>
    </Screen>
  );
}

function describe(value: Record<string, unknown> | undefined): string {
  if (!value) return '—';
  if (typeof value.text === 'string') return value.text;
  if (typeof value.number === 'number') return String(value.number);
  if (typeof value.bool === 'boolean') return value.bool ? 'yes' : 'no';
  if (typeof value.choice === 'string') return value.choice;
  if (Array.isArray(value.photos)) return `${value.photos.length} photo`;
  if (value.geo) return 'location captured';
  return '—';
}

const styles = StyleSheet.create({
  body: { padding: space.lg, gap: space.md, paddingBottom: space.xxl },
  meta: { gap: 4 },
  answer: { gap: 2, paddingVertical: space.xs },
  key: { color: color.inkMuted, fontSize: font.label, letterSpacing: 1.2 },
  value: { color: color.ink, fontSize: font.mono, fontVariant: ['tabular-nums'] },
  conflict: { gap: 2, paddingVertical: space.sm, borderLeftWidth: 2, borderLeftColor: color.warning, paddingLeft: space.md },
  lost: { color: color.warning, fontSize: font.mono },
  meta2: { color: color.inkFaint, fontSize: font.label },
  note: { color: color.inkFaint, fontSize: font.body, padding: space.lg },
});
