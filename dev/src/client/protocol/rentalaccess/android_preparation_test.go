package rentalaccess_test

// SOURCE_ONLY / NOT_EXECUTED. Metadata qualification is not an Android model,
// phone, SDK, payment or availability result.
import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "testing"
 "time"
 "p11.local/compute/client/protocol/rentalaccess"
 "p11.local/compute/shared/contractspec"
)
func androidPreparationFixture(t *testing.T,protocol string)([]byte,rentalaccess.LocalApproval,time.Time){t.Helper();now:=time.Now().UTC();_,a:=preparationFixture(t,now);a.Manifest.Engine="LMA_LOCAL";a.Manifest.Release="LMA-1.0.0-code65";a.Manifest.Protocol=protocol;a.Manifest.PublicSpec=contractspec.Selection{WorkflowID:"workflow_original",WorkflowRevision:1,DurationMS:60000};raw,_:=json.Marshal(a.Manifest);sum:=sha256.Sum256(raw);a.ManifestHash=hex.EncodeToString(sum[:]);return raw,a,now}
func TestAndroidRentalPreparationRequiresDistinctMediaEngineProfilesAndOriginalApproval(t *testing.T){for _,p:=range []string{"P11_LMA_IMAGES_NATIVE_1","P11_LMA_VIDEOS_NATIVE_1"}{raw,a,now:=androidPreparationFixture(t,p);prepared,e:=rentalaccess.VerifyPreparation(raw,a,now);if e!=nil||prepared.Details().Engine!="LMA_LOCAL"{t.Fatal("distinct Android preparation rejected",e)};if (rentalaccess.MediaPolicy{Profile:rentalaccess.MediaPolicyProfile,Workflow:"workflow_original",Revision:1,Protocol:p,Kind:"PNG",MaximumOutputBytes:65536}).Binds(prepared){t.Fatal("Android preparation masqueraded as ComfyUI execution permission")}}}
func TestAndroidRentalPreparationRejectsTextBillingModelAndUnpublishedDialectSubstitution(t *testing.T){for _,kind:=range []string{"tokens","model","protocol","privacy"}{raw,a,now:=androidPreparationFixture(t,"P11_LMA_IMAGES_NATIVE_1");_ = raw;switch kind{case "tokens":a.Manifest.PublicSpec.OutputTokenLimit=1;case "model":a.Manifest.PublicSpec=contractspec.Selection{ModelID:"model_other",DurationMS:60000};case "protocol":a.Manifest.Protocol="P11_CHAT_TEXT_NATIVE_1";case "privacy":a.Manifest.Privacy="PLATFORM_BLIND"};changed,_:=json.Marshal(a.Manifest);sum:=sha256.Sum256(changed);a.ManifestHash=hex.EncodeToString(sum[:]);if _,e:=rentalaccess.VerifyPreparation(changed,a,now);e==nil{t.Fatal("unsupported Android semantics admitted",kind)}}}
func TestAndroidPreparationDoesNotGrantAnExecutionOrTrustIncomingMetadataAsApproval(t *testing.T){raw,a,now:=androidPreparationFixture(t,"P11_LMA_VIDEOS_NATIVE_1");a.Manifest.Device="device_replaced";if _,e:=rentalaccess.VerifyPreparation(raw,a,now);e==nil{t.Fatal("received metadata replaced approved device")};_,a,now=androidPreparationFixture(t,"P11_LMA_VIDEOS_NATIVE_1");a.PrepareUntil=now.Add(121*time.Second);raw,_=json.Marshal(a.Manifest);if _,e:=rentalaccess.VerifyPreparation(raw,a,now);e==nil{t.Fatal("Android preparation bypassed two-minute bound")}}
