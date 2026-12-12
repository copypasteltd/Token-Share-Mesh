package controlhttp

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"p11.local/compute/shared/ids"
	"strconv"
	"strings"
)

//go:embed routes.json
var routeDocument []byte

type registeredRoute struct {
	OperationID string `json:"operation_id"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Handler     string `json:"handler"`
	Anonymous   bool   `json:"anonymous"`
}

func (s *Server) loadRoutes() bool {
	var manifest struct {
		Version    string            `json:"version"`
		BasePath   string            `json:"base_path"`
		Scope      string            `json:"scope"`
		Operations []registeredRoute `json:"operations"`
	}
	if json.Unmarshal(routeDocument, &manifest) != nil || manifest.Version != "P11_CONTROL_HTTP_R026" || manifest.BasePath != prefix || len(manifest.Operations) == 0 {
		return false
	}
	pairs, operations := map[string]bool{}, map[string]bool{}
	for _, r := range manifest.Operations {
		key := r.Method + " " + r.Path
		if !ids.Valid(r.OperationID) || pairs[key] || operations[r.OperationID] || s.handlerNamed(r.Handler) == nil || !strings.HasPrefix(r.Path, "/") ||
			(r.Method != "GET" && r.Method != "POST" && r.Method != "DELETE" && r.Method != "PATCH") {
			return false
		}
		pairs[key], operations[r.OperationID] = true, true
	}
	s.routes = manifest.Operations
	return true
}
func (s *Server) handlerNamed(name string) handler {
	switch name {
	case "closeSellerFinanceOrder":
		return s.closeSellerFinanceOrder
	case "getOrderSellerFinance":
		return s.getOrderSellerFinance
	case "listOwnSettlements":
		return s.listOwnSettlements
	case "listSettlementBatchQueue":
		return s.listSettlementBatchQueue
	case "getSettlement":
		return s.getSettlement
	case "getSettlementBatch":
		return s.getSettlementBatch
	case "listSellerFinanceRoutes":
		return s.listSellerFinanceRoutes
	case "createSettlementBatch":
		return s.createSettlementBatch
	case "approveSettlementBatch":
		return s.approveSettlementBatch
	case "submitSettlementBatch":
		return s.submitSettlementBatch
	case "querySettlementBatch":
		return s.querySettlementBatch
	case "getSellerFinanceHistory":
		return s.getSellerFinanceHistory
	case "getSellerFinanceItems":
		return s.getSellerFinanceItems
	case "getSellerFinanceIssues":
		return s.getSellerFinanceIssues
	case "getDisputePolicy":
		return s.getDisputePolicy
	case "recoverDisputeCopy":
		return s.recoverDisputeCopy
	case "abandonDisputeCopy":
		return s.abandonDisputeCopy
	case "createDispute":
		return s.createDispute
	case "getDispute":
		return s.getDispute
	case "listOrderDisputes":
		return s.listOrderDisputes
	case "listDisputeQueue":
		return s.listDisputeQueue
	case "claimDisputeReview":
		return s.claimDisputeReview
	case "replyDispute":
		return s.replyDispute
	case "recordDisputeDecision":
		return s.recordDisputeDecision
	case "createAppeal":
		return s.createAppeal
	case "closeDispute":
		return s.closeDispute
	case "createDisputeCopy":
		return s.createDisputeCopy
	case "readDisputeCopy":
		return s.readDisputeCopy
	case "confirmDisputeCopyRead":
		return s.confirmDisputeCopyRead
	case "revokeDisputeCopy":
		return s.revokeDisputeCopy
	case "getDisputeHistory":
		return s.getDisputeHistory
	case "createReview":
		return s.createReview
	case "getOrderReviews":
		return s.getOrderReviews
	case "getTradeReview":
		return s.getTradeReview
	case "getSellerReputation":
		return s.getSellerReputation
	case "createReviewAppeal":
		return s.createReviewAppeal
	case "listReviewModerationQueue":
		return s.listReviewModerationQueue
	case "decideReviewModeration":
		return s.decideReviewModeration
	case "getReviewHistory":
		return s.getReviewHistory
	case "reserveOriginalBlindDelivery":
		return s.reserveOriginalBlindDelivery
	case "getOriginalBlindDelivery":
		return s.getOriginalBlindDelivery
	case "recordOriginalBlindReadReceipt":
		return s.recordOriginalBlindReadReceipt
	case "issueOriginalBlindExecution":
		return s.issueOriginalBlindExecution
	case "getOriginalBlindExecution":
		return s.getOriginalBlindExecution
	case "getOriginalBlindExecutionEvidence":
		return s.getOriginalBlindExecutionEvidence
	case "claimOriginalBlindExecution":
		return s.claimOriginalBlindExecution
	case "reportOriginalBlindExecution":
		return s.reportOriginalBlindExecution
	case "prepareOriginalBlindCall":
		return s.prepareOriginalBlindCall
	case "getOriginalBlindCall":
		return s.getOriginalBlindCall
	case "authorizeOriginalBlindObject":
		return s.authorizeOriginalBlindObject
	case "getOriginalBlindObject":
		return s.getOriginalBlindObject
	case "beginOriginalBlindObject":
		return s.beginOriginalBlindObject
	case "putOriginalBlindChunk":
		return s.putOriginalBlindChunk
	case "sealOriginalBlindObject":
		return s.sealOriginalBlindObject
	case "getOriginalBlindChunk":
		return s.getOriginalBlindChunk
	case "revokeOriginalBlindCall":
		return s.revokeOriginalBlindCall
	case "registerEndpointBundle":
		return s.registerEndpointBundle
	case "listOwnEndpointBundles":
		return s.listOwnEndpointBundles
	case "getOwnEndpointBundle":
		return s.getOwnEndpointBundle
	case "rotateEndpointBundle":
		return s.rotateEndpointBundle
	case "revokeEndpointBundle":
		return s.revokeEndpointBundle
	case "getOrderEndpointBundle":
		return s.getOrderEndpointBundle
	case "beginOriginalResultContent":
		return s.beginOriginalResultContent
	case "putOriginalResultChunk":
		return s.putOriginalResultChunk
	case "sealOriginalResultContent":
		return s.sealOriginalResultContent
	case "createOriginalResultReadGrant":
		return s.createOriginalResultReadGrant
	case "getOriginalResultContent":
		return s.getOriginalResultContent
	case "getOriginalResultChunk":
		return s.getOriginalResultChunk
	case "getOriginalResultUploadStatus":
		return s.getOriginalResultUploadStatus
	case "getJob":
		return s.getJob
	case "cancelJob":
		return s.cancelJob
	case "recordBuyerReceipt":
		return s.recordBuyerReceipt
	case "getOrderBill":
		return s.getOrderBill
	case "registerAttemptDelivery":
		return s.registerAttemptDelivery
	case "recordAttemptUsage":
		return s.recordAttemptUsage
	case "createRefund":
		return s.createRefund
	case "getRefund":
		return s.getRefund
	case "listOrderRefunds":
		return s.listOrderRefunds
	case "listRefundReviews":
		return s.listRefundReviews
	case "getRefundReview":
		return s.getRefundReview
	case "decideRefundReview":
		return s.decideRefundReview
	case "revokeRefundReview":
		return s.revokeRefundReview
	case "listOrderPaymentOptions":
		return s.listOrderPaymentOptions
	case "getOrderPayment":
		return s.getOrderPayment
	case "getPaymentChallenge":
		return s.getPaymentChallenge
	case "submitMachinePaymentProof":
		return s.submitMachinePaymentProof
	case "getMachinePaymentRecovery":
		return s.getMachinePaymentRecovery
	case "createPaymentIntent":
		return s.createPaymentIntent
	case "getPayment":
		return s.getPayment
	case "createRentalSession":
		return s.createRentalSession
	case "listRentalGapContexts":
		return s.listRentalGapContexts
	case "submitRentalGapVerification":
		return s.submitRentalGapVerification
	case "getRentalGapVerification":
		return s.getRentalGapVerification
	case "listRentalGapVerifications":
		return s.listRentalGapVerifications
	case "reviewRentalGapVerification":
		return s.reviewRentalGapVerification
	case "revokeRentalGapVerification":
		return s.revokeRentalGapVerification
	case "listRentalMeterCalculationGaps":
		return s.listRentalMeterCalculationGaps
	case "calculateRentalMeterStatement":
		return s.calculateRentalMeterStatement
	case "getRentalMeterStatement":
		return s.getRentalMeterStatement
	case "getRentalMeterCalculation":
		return s.getRentalMeterCalculation
	case "listRentalMeterCalculationItems":
		return s.listRentalMeterCalculationItems
	case "decideRentalMeterStatement":
		return s.decideRentalMeterStatement
	case "getRentalSession":
		return s.getRentalSession
	case "getRentalGrantExpectation":
		return s.getRentalGrantExpectation
	case "confirmRentalControl":
		return s.confirmRentalControl
	case "applyRentalIntervalMeterSource":
		return s.applyRentalIntervalMeterSource
	case "getRentalIntervalMeterSourceApplication":
		return s.getRentalIntervalMeterSourceApplication
	case "listRentalIntervalMeterSources":
		return s.listRentalIntervalMeterSources
	case "reviewRentalIntervalMeterSource":
		return s.reviewRentalIntervalMeterSource
	case "revokeRentalIntervalMeterSource":
		return s.revokeRentalIntervalMeterSource
	case "submitRentalIntervalVerification":
		return s.submitRentalIntervalVerification
	case "getRentalIntervalVerification":
		return s.getRentalIntervalVerification
	case "listRentalIntervalVerifications":
		return s.listRentalIntervalVerifications
	case "reviewRentalIntervalVerification":
		return s.reviewRentalIntervalVerification
	case "revokeRentalIntervalVerification":
		return s.revokeRentalIntervalVerification
	case "getRentalVerifiedAvailability":
		return s.getRentalVerifiedAvailability
	case "recordRentalAvailability":
		return s.recordRentalAvailability
	case "getRentalAvailabilityCandidate":
		return s.getRentalAvailabilityCandidate
	case "listRentalAvailabilityCandidates":
		return s.listRentalAvailabilityCandidates
	case "createRentalReadinessChallenge":
		return s.createRentalReadinessChallenge
	case "submitRentalReadinessObservation":
		return s.submitRentalReadinessObservation
	case "getRentalReadinessObservation":
		return s.getRentalReadinessObservation
	case "listRentalReadinessObservations":
		return s.listRentalReadinessObservations
	case "reviewRentalReadinessObservation":
		return s.reviewRentalReadinessObservation
	case "revokeRentalReadinessObservation":
		return s.revokeRentalReadinessObservation
	case "listRentalReadinessSources":
		return s.listRentalReadinessSources
	case "revokeRentalReadinessSource":
		return s.revokeRentalReadinessSource
	case "claimRentalPreparation":
		return s.claimRentalPreparation
	case "submitRentalCleanupInspection":
		return s.submitRentalCleanupInspection
	case "getRentalCleanupInspection":
		return s.getRentalCleanupInspection
	case "listRentalCleanupInspections":
		return s.listRentalCleanupInspections
	case "reviewRentalCleanupInspection":
		return s.reviewRentalCleanupInspection
	case "revokeRentalCleanupInspection":
		return s.revokeRentalCleanupInspection
	case "listRentalCleanupInspectionSources":
		return s.listRentalCleanupInspectionSources
	case "revokeRentalCleanupInspectionSource":
		return s.revokeRentalCleanupInspectionSource
	case "recordRentalCleanup":
		return s.recordRentalCleanup
	case "confirmRentalCleanup":
		return s.confirmRentalCleanup
	case "getRentalCleanupContext":
		return s.getRentalCleanupContext
	case "getRentalCleanup":
		return s.getRentalCleanup
	case "recordRentalDeviceReady":
		return s.recordRentalDeviceReady
	case "confirmRentalReady":
		return s.confirmRentalReady
	case "stopRentalSession":
		return s.stopRentalSession
	case "createRentalAccessGrant":
		return s.createRentalAccessGrant
	case "getExecutionManifest":
		return s.getExecutionManifest
	case "getExecutionInput":
		return s.getExecutionInput
	case "recordAttemptProgress":
		return s.recordAttemptProgress
	case "recordAttemptCleanup":
		return s.recordAttemptCleanup
	case "claimLease":
		return s.claimLease
	case "routeContracts":
		return s.routeContracts
	case "getRouteContract":
		return s.getRouteContract
	case "createPairing":
		return s.createPairing
	case "enrollDevice":
		return s.enrollDevice
	case "getDevice":
		return s.getDevice
	case "ownDevices":
		return s.ownDevices
	case "heartbeat":
		return s.heartbeat
	case "deviceState":
		return s.deviceState
	case "devicePolicy":
		return s.devicePolicy
	case "sellerProfile":
		return s.sellerProfile
	case "sellerApplication":
		return s.sellerApplication
	case "sellerExit":
		return s.sellerExit
	case "recordConsent":
		return s.recordConsent
	case "ownListings":
		return s.ownListings
	case "ownListing":
		return s.ownListing
	case "listingState":
		return s.listingState
	case "challenge":
		return s.challenge
	case "login":
		return s.login
	case "currentSession":
		return s.currentSession
	case "me":
		return s.me
	case "keys":
		return s.keys
	case "revokeKey":
		return s.revokeKey
	case "services":
		return s.services
	case "quote":
		return s.quote
	case "getQuote":
		return s.getQuote
	case "order":
		return s.order
	case "getOrder":
		return s.getOrder
	}
	return nil
}
func pathMatches(pattern, path string) bool {
	a, b := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(a) != len(b) {
		return false
	}
	for i, segment := range a {
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if segment == "{cipher_chunk_index}" {
				n, e := strconv.Atoi(b[i])
				if e != nil || n < 0 || n > 2111 || strconv.Itoa(n) != b[i] {
					return false
				}
				continue
			}
			if segment == "{chunk_index}" {
				n, e := strconv.Atoi(b[i])
				if e != nil || n < 0 || n > 1023 || strconv.Itoa(n) != b[i] {
					return false
				}
				continue
			}
			if segment == "{source_digest}" {
				if len(b[i]) != 64 || strings.IndexFunc(b[i], func(c rune) bool { return !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') }) >= 0 {
					return false
				}
				continue
			}
			if !ids.Valid(b[i]) {
				return false
			}
		} else if segment != b[i] {
			return false
		}
	}
	return true
}
func (s *Server) route(r *http.Request) (handler, string, bool) {
	var selected *registeredRoute
	methods := []string{}
	for i := range s.routes {
		entry := &s.routes[i]
		if !pathMatches(prefix+entry.Path, r.URL.Path) {
			continue
		}
		methods = append(methods, entry.Method)
		if selected == nil || entry.Method == r.Method {
			selected = entry
		}
	}
	if selected == nil {
		return nil, "", false
	}
	return s.handlerNamed(selected.Handler), strings.Join(methods, ","), selected.Anonymous
}
