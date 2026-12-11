import { useEffect } from 'react';
import { ScrollView, StyleSheet, Text, View } from 'react-native';
import { ActionButton, Hairline, Pill, Row, Screen } from '../components/primitives';
import { useAppDispatch, useAppSelector } from '../store/hooks';
import { loadCatalogue } from '../store/dataSlice';
import { refreshPending, runSync } from '../store/syncSlice';
import { signOut } from '../store/authSlice';
import { color, font, space } from '../theme/tokens';
import type { Inspection } from '../api/types';
import type { NativeStackScreenProps } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../navigation/types';

function statusTone(status: string): 'neutral' | 'accent' | 'warn' | 'ok' {
  if (status === 'draft') return 'warn';
  if (status === 'submitted') return 'accent';
  if (status === 'reviewed') return 'ok';
  return 'neutral';
}

export function HomeScreen({ navigation }: NativeStackScreenProps<RootStackParamList, 'Home'>) {
  const dispatch = useAppDispatch();
  const { user } = useAppSelector((state) => state.auth);
  const { sites, inspections, drafts, loading, error } = useAppSelector((state) => state.data);
  const { pending, running, lastResult, lastSyncAt } = useAppSelector((state) => state.sync);

  useEffect(() => {
    void dispatch(loadCatalogue());
    void dispatch(refreshPending());
  }, [dispatch]);

  const localDrafts = Object.values(drafts).filter((draft) => draft.status === 'draft');
  const serverInspections: Inspection[] = inspections;

  return (
    <Screen
      context={user?.email ?? 'attest'}
      title="Inspections"
      right={<ActionButton title="Sign out" kind="ghost" onPress={() => void dispatch(signOut())} />}
    >
      <Row>
        <View style={styles.syncCell}>
          <Text style={styles.syncLabel}>PENDING</Text>
          <Text style={styles.syncValue}>{pending.length}</Text>
        </View>
        <View style={styles.syncCell}>
          <Text style={styles.syncLabel}>LAST SYNC</Text>
          <Text style={styles.syncValue}>{lastSyncAt ? new Date(lastSyncAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : 'never'}</Text>
        </View>
        <View style={styles.syncAction}>
          <ActionButton
            title={running ? 'Syncing' : 'Sync'}
            disabled={running}
            onPress={() => {
              void dispatch(runSync()).then(() => dispatch(loadCatalogue()));
            }}
          />
        </View>
      </Row>
      {lastResult ? (
        <Text style={styles.result}>
          {`pushed ${lastResult.pushed} · pulled ${lastResult.pulled} · conflicts ${lastResult.conflicts} · refused ${lastResult.refused}`}
        </Text>
      ) : null}
      <Hairline strong />

      <ScrollView contentContainerStyle={styles.list}>
        <Text style={styles.section}>On this device</Text>
        {localDrafts.length === 0 ? <Text style={styles.empty}>No unsent drafts.</Text> : null}
        {localDrafts.map((draft) => (
          <Row key={draft.id} onPress={() => navigation.navigate('Form', { inspectionId: draft.id })}>
            <View style={styles.rowMain}>
              <Text style={styles.rowTitle}>{draft.template.key}</Text>
              <Text style={styles.rowMeta}>
                {`started ${new Date(draft.started_at ?? new Date().toISOString()).toLocaleString([], {
                  month: 'short',
                  day: 'numeric',
                  hour: '2-digit',
                  minute: '2-digit',
                })}`}
              </Text>
            </View>
            <Pill text="draft" tone="warn" />
          </Row>
        ))}

        <View style={styles.sectionRow}>
          <Text style={styles.section}>On the server</Text>
          {loading ? <Text style={styles.empty}>loading</Text> : null}
        </View>
        {serverInspections.length === 0 ? <Text style={styles.empty}>Nothing submitted yet.</Text> : null}
        {serverInspections.map((inspection) => (
          <Row key={inspection.id} onPress={() => navigation.navigate('Inspection', { inspectionId: inspection.id })}>
            <View style={styles.rowMain}>
              <Text style={styles.rowTitle}>{inspection.template.key}</Text>
              <Text style={styles.rowMeta}>
                {`${new Date(inspection.started_at ?? new Date().toISOString()).toLocaleDateString()} · rev ${inspection.rev}${
                  inspection.conflicts && inspection.conflicts.length > 0 ? ` · ${inspection.conflicts.length} conflict` : ''
                }`}
              </Text>
            </View>
            <Pill text={inspection.status} tone={statusTone(inspection.status)} />
          </Row>
        ))}

        <View style={styles.sitesHeader}>
          <Text style={styles.section}>Start an inspection</Text>
        </View>
        {sites.map((site) => (
          <Row key={site.id} onPress={() => navigation.navigate('Start', { siteId: site.id })}>
            <View style={styles.rowMain}>
              <Text style={styles.rowTitle}>{site.name}</Text>
              <Text style={styles.rowMeta}>{`${site.customer ?? '—'} · ${site.template_key}`}</Text>
            </View>
            <Text style={styles.chevron}>›</Text>
          </Row>
        ))}
        {error ? <Text style={styles.error}>{error}</Text> : null}
      </ScrollView>
    </Screen>
  );
}

const styles = StyleSheet.create({
  syncCell: { gap: 2 },
  syncLabel: { color: color.inkMuted, fontSize: font.micro, letterSpacing: 1.2 },
  syncValue: { color: color.ink, fontSize: font.body, fontVariant: ['tabular-nums'] },
  syncAction: { width: 110 },
  result: { color: color.inkMuted, fontSize: font.label, paddingHorizontal: space.lg, paddingBottom: space.sm },
  list: { paddingBottom: space.xxl },
  section: { color: color.inkMuted, fontSize: font.label, letterSpacing: 1.4, paddingHorizontal: space.lg, paddingTop: space.lg, paddingBottom: space.sm },
  sectionRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  sitesHeader: { marginTop: space.md },
  empty: { color: color.inkFaint, fontSize: font.body, paddingHorizontal: space.lg, paddingVertical: space.sm },
  rowMain: { flexShrink: 1, gap: 2 },
  rowTitle: { color: color.ink, fontSize: font.body },
  rowMeta: { color: color.inkMuted, fontSize: font.label },
  chevron: { color: color.inkFaint, fontSize: font.title },
  error: { color: color.danger, fontSize: font.body, padding: space.lg },
});
