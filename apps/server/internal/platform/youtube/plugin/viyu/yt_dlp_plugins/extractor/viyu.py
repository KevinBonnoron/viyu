from yt_dlp.extractor.youtube import YoutubeIE


# yt-dlp builds one address per caption format, translation language and dubbed track, and has no option to skip them:
# a dubbed video spends seconds on 26,000 addresses nobody reads. One format is the least it accepts.
class _ViyuYoutubeIE(YoutubeIE, plugin_name='viyu'):
    _SUBTITLE_FORMATS = ('vtt',)
