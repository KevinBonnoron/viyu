import { Video } from 'lucide-react';
import { EmptyState } from '@/components/empty-state';
import { PageTitle } from '@/components/page-title';
import { RecordNotFound } from '@/components/record-not-found';
import { PlayerScreen, PlayerSkeleton, UnavailableEpisode } from '@/features/video/components/video-player';
import { usePreparedVideo } from '@/features/video/hooks/use-prepared-video';
import { recordTitles } from '@/features/video/utils/titles';
import { useStoredVideo } from '@/hooks/useStoredVideo';
import { useI18n } from '@/providers/i18n-provider';

interface RecordPlayerProps {
  videoId: string;
  source?: string;
  series?: string;
  playlist?: string;
  startAt?: number;
}

/** Plays the video of a `videos` record. `source` is the connected source the video is read through. */
export function RecordPlayer(props: RecordPlayerProps) {
  return <OpenedVideo key={`${props.source ?? 'public'}:${props.videoId}`} {...props} />;
}

/** The player opens on a record that has a title: one known by its id alone waits for the server to complete it. */
function OpenedVideo({ videoId, source, series, playlist, startAt }: RecordPlayerProps) {
  const { t } = useI18n();
  const { record, isReady } = useStoredVideo(videoId);
  const { settled, refusal } = usePreparedVideo(videoId, source);
  if (record && recordTitles(record.titles).title) {
    return <PlayerScreen record={record} settled={settled} source={source} series={series} playlist={playlist} startAt={startAt} />;
  }
  const failure = isReady && !record ? 'notFound.video.description' : refusal;
  if (failure && (series || playlist)) {
    return <UnavailableEpisode videoId={videoId} series={series} playlist={playlist} source={source} message={failure} />;
  }
  if (isReady && !record) {
    return <RecordNotFound kind="video" />;
  }
  if (refusal) {
    return (
      <div className="space-y-6">
        <PageTitle>{t('player.errorTitle')}</PageTitle>
        <EmptyState icon={Video} title={t('player.errorTitle')} description={t(refusal)} />
      </div>
    );
  }
  return <PlayerSkeleton />;
}
