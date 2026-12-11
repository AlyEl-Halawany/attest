import { useEffect } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import { ActionButton, Hairline, Label, Pill, Row, Screen } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { refreshPending, runSync } from '../store/syncSlice';
import { color, font, space } from '../theme/tokens';

// What the technician needs to know before walking out of signal: what is
// still on the device, and whether the last sync was accepted.
export function SyncScreen() {
  const dispatch = useAppDispatch();
  const { pending, running, lastResult, error } = useAppSelector((state) => state.sync);

  useEffect(() => {
    void dispatch(refreshPending());
  }, [dispatch]);

  return (
    <Screen context="Outbox" title="Sync">
      <ScrollView contentContainerStyle={styles.body}>
        <Row>
          <View>
            <Label>Queued operations</Label>
            <Text style={styles.count}>{pending.length}</Text>
          </View>
          <View style={styles.action}>
            <ActionButton
              title={running ? 'Syncing' : 'Sync now'}
              disabled={running}
              onPress={() => {
                void dispatch(runSync()).then(() => dispatch(refreshPending()));
              }}
            />
          </View>
        </Row>
        <Hairline strong />

        {lastResult ? (
          <View style={styles.result}>
            <Pill text={`pushed ${lastResult.pushed}`} tone="ok" />
            <Pill text={`pulled ${lastResult.pulled}`} tone="accent" />
            <Pill text={`conflicts ${lastResult.conflicts}`} tone={lastResult.conflicts > 0 ? 'warn' : 'neutral'} />
            <Pill text={`refused ${lastResult.refused}`} tone={lastResult.refused > 0 ? 'danger' : 'neutral'} />
          </View>
        ) : null}
        {error ? <Text style={styles.error}>{error}</Text> : null}

        {pending.length === 0 ? (
          <Text style={styles.empty}>Nothing waiting. Everything this device captured has been accepted.</Text>
        ) : null}

        {pending.map((op) => (
          <Row key={op.op_id}>
            <View style={styles.opMain}>
              <Text style={styles.opKind}>{op.kind}</Text>
              <Text style={styles.opMeta}>{`${op.inspection_id}${op.field_key ? ` · ${op.field_key}` : ''}`}</Text>
            </View>
            <Text style={styles.opSeq}>{`#${op.client_seq}`}</Text>
          </Row>
        ))}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  body: { paddingBottom: space.xxl },
  count: { color: color.ink, fontSize: font.display, fontVariant: ['tabular-nums'] },
  action: { width: 140 },
  result: { flexDirection: 'row', flexWrap: 'wrap', gap: space.sm, padding: space.lg },
  empty: { color: color.inkFaint, fontSize: font.body, padding: space.lg },
  error: { color: color.danger, fontSize: font.body, padding: space.lg },
  opMain: { gap: 2, flexShrink: 1 },
  opKind: { color: color.ink, fontSize: font.body },
  opMeta: { color: color.inkMuted, fontSize: font.label },
  opSeq: { color: color.inkFaint, fontSize: font.mono },
});
