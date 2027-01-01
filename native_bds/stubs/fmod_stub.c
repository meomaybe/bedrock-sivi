/* Auto-generated headless FMOD stub for libminecraftpe.so (imports: 62 symbols).
 * FMOD_RESULT == int; 0 == FMOD_OK. Methods never dereference 'this'. */
#include <stdint.h>

__attribute__((visibility("default")))
int FMOD_Memory_GetStats(int* currentalloced, int* maxalloced, int blocking) {
    (void)blocking;
    if (currentalloced) *currentalloced = 0;
    if (maxalloced) *maxalloced = 0;
    return 0;
}
typedef int FMOD_RESULT;
__attribute__((visibility("default")))
FMOD_RESULT FMOD_System_Create(void** system, unsigned int version) {
    (void)version;
    if (system) *system = (void*)(uintptr_t)0x464d4f44u; /* 'FMOD' fake handle */
    return 0;
}
__attribute__((visibility("default"))) int _ZN4FMOD12ChannelGroup8addGroupEPS0_bPPNS_13DSPConnectionE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl11getDSPClockEPyS1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl12addFadePointEyf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl13getFadePointsEPjPyPf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl13setVolumeRampEb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl15set3DAttributesEPK11FMOD_VECTORS3_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl16removeFadePointsEyy(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl19get3DMinMaxDistanceEPfS1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl4stopEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl7getModeEPj(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl7getMuteEPb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl7setMuteEb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl8getPitchEPf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl8setDelayEyyb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl8setPitchEf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl9getPausedEPb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl9getVolumeEPf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl9isPlayingEPb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl9setPausedEb(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD14ChannelControl9setVolumeEf(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound11getSubSoundEiPPS0_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound11getUserDataEPPv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound11setUserDataEPv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound12getOpenStateEP14FMOD_OPENSTATEPjPbS4_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound15getNumSubSoundsEPi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound19set3DMinMaxDistanceEff(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound7getModeEPj(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound7releaseEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound7setModeEj(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD5Sound9getFormatEP15FMOD_SOUND_TYPEP17FMOD_SOUND_FORMATPiS5_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System10getVersionEPjS1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System11createSoundEPKcjP22FMOD_CREATESOUNDEXINFOPPNS_5SoundE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System11getCPUUsageEP14FMOD_CPU_USAGE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System11mixerResumeEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System11setCallbackEPF11FMOD_RESULTP11FMOD_SYSTEMjPvS4_S4_Ej(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System11setUserDataEPv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System12createStreamEPKcjP22FMOD_CREATESOUNDEXINFOPPNS_5SoundE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System12getFileUsageEPxS1_S1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System12mixerSuspendEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System13getDriverInfoEiPciP9FMOD_GUIDPiP16FMOD_SPEAKERMODES4_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System13getNumDriversEPi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System13set3DSettingsEfff(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System13setFileSystemEPF11FMOD_RESULTPKcPjPPvS5_EPFS1_S5_S5_EPFS1_S5_S5_jS4_S5_EPFS1_S5_jS5_EPFS1_P18FMOD_ASYNCREADINFOS5_ESI_i(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System17getSoftwareFormatEPiP16FMOD_SPEAKERMODES1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System17set3DNumListenersEi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System18createChannelGroupEPKcPPNS_12ChannelGroupE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System18getChannelsPlayingEPiS1_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System21getMasterChannelGroupEPPNS_12ChannelGroupE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System23set3DListenerAttributesEiPK11FMOD_VECTORS3_S3_S3_(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System4initEijPv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System6updateEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System7releaseEv(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System9playSoundEPNS_5SoundEPNS_12ChannelGroupEbPPNS_7ChannelE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System9setDriverEi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD6System9setOutputE15FMOD_OUTPUTTYPE(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD7Channel11getPositionEPjj(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD7Channel11setPositionEjj(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD7Channel11setPriorityEi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD7Channel12setLoopCountEi(void) { return 0; }
__attribute__((visibility("default"))) int _ZN4FMOD7Channel15getChannelGroupEPPNS_12ChannelGroupE(void) { return 0; }
